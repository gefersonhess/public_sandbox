package com.example.contract.jvm;

import com.example.contract.jvm.Model.Call;
import com.example.contract.jvm.Model.Endpoint;
import com.example.contract.jvm.Model.Schema;
import com.example.contract.jvm.Model.Service;
import com.example.contract.jvm.Model.Unresolved;
import com.example.contract.jvm.SchemaBuilder.Role;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.SerializationFeature;
import org.objectweb.asm.Opcodes;
import org.objectweb.asm.tree.AbstractInsnNode;
import org.objectweb.asm.tree.AnnotationNode;
import org.objectweb.asm.tree.ClassNode;
import org.objectweb.asm.tree.LineNumberNode;
import org.objectweb.asm.tree.MethodNode;

import java.io.IOException;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public final class JvmAnalyzer {
    private static final String WEB = "Lorg/springframework/web/bind/annotation/";
    private static final String EXCHANGE = "Lorg/springframework/web/service/annotation/";
    private static final Map<String, String> MAPPINGS = Map.of(
            WEB + "GetMapping;", "GET", WEB + "PostMapping;", "POST", WEB + "PutMapping;", "PUT",
            WEB + "DeleteMapping;", "DELETE", WEB + "PatchMapping;", "PATCH", WEB + "RequestMapping;", "");
    private static final Map<String, String> EXCHANGES = Map.of(
            EXCHANGE + "GetExchange;", "GET", EXCHANGE + "PostExchange;", "POST", EXCHANGE + "PutExchange;", "PUT",
            EXCHANGE + "DeleteExchange;", "DELETE", EXCHANGE + "PatchExchange;", "PATCH", EXCHANGE + "HttpExchange;", "");
    private static final Pattern PLACEHOLDER = Pattern.compile("^\\$\\{([^}:]+)(?::[^}]*)?}(.*)$");

    private JvmAnalyzer() {
    }

    public static void main(String[] args) throws IOException {
        if (args.length != 1) {
            System.err.println("usage: jvm-analyzer <service-dir>");
            System.exit(2);
        }
        Path dir = Path.of(args[0]).toAbsolutePath().normalize();
        Service service = analyze(dir.resolve("target/classes"), dir.getFileName().toString());
        new ObjectMapper().enable(SerializationFeature.INDENT_OUTPUT).writeValue(System.out, service);
    }

    static Service analyze(Path classesDir, String serviceName) throws IOException {
        if (!Files.isDirectory(classesDir)) {
            throw new IOException("compiled classes not found: " + classesDir);
        }
        ClassIndex index = ClassIndex.load(classesDir);
        try (URLClassLoader loader = new URLClassLoader(new URL[]{classesDir.toUri().toURL()}, JvmAnalyzer.class.getClassLoader())) {
            SchemaBuilder schemas = new SchemaBuilder(index, loader);
            List<Endpoint> provides = new ArrayList<>();
            List<Call> calls = new ArrayList<>();
            List<Unresolved> unresolved = new ArrayList<>();
            boolean kotlin = false;
            for (ClassNode node : index.all()) {
                kotlin |= ClassIndex.isKotlin(node);
                if (ClassIndex.annotation(node.visibleAnnotations, WEB + "RestController;").isPresent()) {
                    provides.addAll(endpoints(node, schemas));
                }
                if ((node.access & Opcodes.ACC_INTERFACE) != 0) {
                    declarativeCalls(node, schemas, calls, unresolved);
                }
                new RestClientScanner(node, schemas).scan(calls, unresolved);
            }
            return new Service(serviceName, kotlin ? "kotlin" : "java", provides, calls, unresolved);
        }
    }

    private static List<Endpoint> endpoints(ClassNode node, SchemaBuilder schemas) {
        String prefix = ClassIndex.annotation(node.visibleAnnotations, WEB + "RequestMapping;")
                .flatMap(a -> ClassIndex.stringValue(a, "value", "path")).orElse("");
        List<Endpoint> out = new ArrayList<>();
        for (MethodNode m : node.methods) {
            Optional<String[]> mapping = mapping(m.visibleAnnotations, MAPPINGS);
            if (mapping.isEmpty()) {
                continue;
            }
            String signature = m.signature != null ? m.signature : m.desc;
            Schema response = schemas.build(TypeRef.parseMethodReturn(signature), Role.PROVIDER);
            Schema request = null;
            List<TypeRef> params = TypeRef.parseMethodParams(signature);
            for (int i = 0; m.visibleParameterAnnotations != null && i < m.visibleParameterAnnotations.length && i < params.size(); i++) {
                if (ClassIndex.annotation(m.visibleParameterAnnotations[i], WEB + "RequestBody;").isPresent()) {
                    request = schemas.build(params.get(i), Role.PROVIDER);
                }
            }
            String path = normalizePath(prefix + mapping.get()[1]);
            out.add(new Endpoint(mapping.get()[0], path, request, response, source(node, m, null)));
        }
        return out;
    }

    private static void declarativeCalls(ClassNode node, SchemaBuilder schemas, List<Call> calls, List<Unresolved> unresolved) {
        Optional<AnnotationNode> exchange = ClassIndex.annotation(node.visibleAnnotations, EXCHANGE + "HttpExchange;");
        if (exchange.isEmpty()) {
            return;
        }
        String base = ClassIndex.stringValue(exchange.get(), "url", "value").orElse("");
        Matcher placeholder = PLACEHOLDER.matcher(base);
        for (MethodNode m : node.methods) {
            Optional<String[]> mapping = mapping(m.visibleAnnotations, EXCHANGES);
            if (mapping.isEmpty()) {
                continue;
            }
            String method = mapping.get()[0];
            String source = source(node, m, null);
            if (!placeholder.matches()) {
                unresolved.add(new Unresolved(method, "@HttpExchange base URL " + quote(base) + " is not a ${property} placeholder", source));
                continue;
            }
            String signature = m.signature != null ? m.signature : m.desc;
            Schema response = schemas.build(TypeRef.parseMethodReturn(signature), Role.CONSUMER);
            calls.add(new Call(method, placeholder.group(1), normalizePath(placeholder.group(2) + mapping.get()[1]), response, source));
        }
    }

    private static Optional<String[]> mapping(List<AnnotationNode> annotations, Map<String, String> kinds) {
        if (annotations == null) {
            return Optional.empty();
        }
        for (AnnotationNode a : annotations) {
            String method = kinds.get(a.desc);
            if (method == null) {
                continue;
            }
            if (method.isEmpty()) {
                List<String> methods = ClassIndex.enumValues(a, "method");
                method = methods.isEmpty() ? ClassIndex.stringValue(a, "method").orElse("ANY") : methods.get(0);
            }
            return Optional.of(new String[]{method, ClassIndex.stringValue(a, "value", "path", "url").orElse("")});
        }
        return Optional.empty();
    }

    static String source(ClassNode node, MethodNode m, AbstractInsnNode at) {
        int line = -1;
        for (AbstractInsnNode insn = m.instructions.getFirst(); insn != null; insn = insn.getNext()) {
            if (insn instanceof LineNumberNode ln) {
                line = ln.line;
                if (at == null) {
                    break;
                }
            }
            if (insn == at) {
                break;
            }
        }
        String file = node.sourceFile != null ? node.sourceFile : node.name;
        return line > 0 ? file + ":" + line : file + "#" + m.name;
    }

    static String normalizePath(String p) {
        int q = p.indexOf('?');
        if (q >= 0) {
            p = p.substring(0, q);
        }
        p = p.replaceAll("\\{[^}]*}", "{}");
        return p.isEmpty() ? "/" : p;
    }

    static String quote(String s) {
        return "\"" + s + "\"";
    }
}
