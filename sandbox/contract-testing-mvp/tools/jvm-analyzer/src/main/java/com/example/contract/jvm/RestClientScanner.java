package com.example.contract.jvm;

import com.example.contract.jvm.Model.Call;
import com.example.contract.jvm.Model.Unresolved;
import com.example.contract.jvm.SchemaBuilder.Role;
import org.objectweb.asm.Opcodes;
import org.objectweb.asm.Type;
import org.objectweb.asm.tree.AbstractInsnNode;
import org.objectweb.asm.tree.AnnotationNode;
import org.objectweb.asm.tree.ClassNode;
import org.objectweb.asm.tree.FieldInsnNode;
import org.objectweb.asm.tree.FieldNode;
import org.objectweb.asm.tree.FrameNode;
import org.objectweb.asm.tree.InvokeDynamicInsnNode;
import org.objectweb.asm.tree.LabelNode;
import org.objectweb.asm.tree.LdcInsnNode;
import org.objectweb.asm.tree.LineNumberNode;
import org.objectweb.asm.tree.MethodInsnNode;
import org.objectweb.asm.tree.MethodNode;
import org.objectweb.asm.tree.TypeInsnNode;
import org.objectweb.asm.tree.VarInsnNode;

import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.List;
import java.util.Locale;
import java.util.Optional;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

final class RestClientScanner {
    private static final String REST_CLIENT = "org/springframework/web/client/RestClient";
    private static final String VALUE = "Lorg/springframework/beans/factory/annotation/Value;";
    private static final Set<String> HTTP_METHODS = Set.of("get", "post", "put", "patch", "delete");
    private static final Pattern PLACEHOLDER = Pattern.compile("^\\$\\{([^}:]+)(?::[^}]*)?}$");

    private sealed interface Value permits Lit, FieldRef, Concat, Local, ClassConst, Other {
    }

    private record Lit(String text) implements Value {
    }

    private record FieldRef(String owner, String name) implements Value {
    }

    private record Concat(List<Value> parts) implements Value {
    }

    private record Local(int slot) implements Value {
    }

    private record ClassConst(String internalName) implements Value {
    }

    private record Other() implements Value {
    }

    private static final class Pending {
        final String method;
        final Value url;
        final String source;
        String responseType;

        Pending(String method, Value url, String source) {
            this.method = method;
            this.url = url;
            this.source = source;
        }
    }

    private final ClassNode node;
    private final SchemaBuilder schemas;

    RestClientScanner(ClassNode node, SchemaBuilder schemas) {
        this.node = node;
        this.schemas = schemas;
    }

    void scan(List<Call> calls, List<Unresolved> unresolved) {
        for (MethodNode m : node.methods) {
            for (Pending p : scanMethod(m)) {
                resolve(p, calls, unresolved);
            }
        }
    }

    private List<Pending> scanMethod(MethodNode m) {
        List<Pending> pending = new ArrayList<>();
        Deque<Value> stack = new ArrayDeque<>();
        String httpMethod = null;
        for (AbstractInsnNode insn = m.instructions.getFirst(); insn != null; insn = insn.getNext()) {
            if (insn instanceof LabelNode || insn instanceof LineNumberNode || insn instanceof FrameNode) {
                continue;
            }
            int op = insn.getOpcode();
            if (insn instanceof VarInsnNode v) {
                if (op >= Opcodes.ILOAD && op <= Opcodes.ALOAD) {
                    stack.push(new Local(v.var));
                } else {
                    pop(stack, 1);
                }
            } else if (insn instanceof LdcInsnNode ldc) {
                stack.push(ldc.cst instanceof String s ? new Lit(s) : ldc.cst instanceof Type t ? new ClassConst(t.getInternalName()) : new Other());
            } else if (insn instanceof FieldInsnNode f) {
                switch (op) {
                    case Opcodes.GETFIELD -> {
                        pop(stack, 1);
                        stack.push(new FieldRef(f.owner, f.name));
                    }
                    case Opcodes.GETSTATIC -> stack.push(new FieldRef(f.owner, f.name));
                    case Opcodes.PUTFIELD -> pop(stack, 2);
                    default -> pop(stack, 1);
                }
            } else if (insn instanceof InvokeDynamicInsnNode indy) {
                List<Value> args = popArgs(stack, Type.getArgumentTypes(indy.desc).length);
                stack.push(indy.name.equals("makeConcatWithConstants") ? concat(indy, args) : new Other());
            } else if (insn instanceof MethodInsnNode call) {
                List<Value> args = popArgs(stack, Type.getArgumentTypes(call.desc).length);
                if (op != Opcodes.INVOKESTATIC) {
                    pop(stack, 1);
                }
                if (call.owner.equals(REST_CLIENT) && HTTP_METHODS.contains(call.name) && call.desc.startsWith("()")) {
                    httpMethod = call.name.toUpperCase(Locale.ROOT);
                } else if (call.owner.startsWith(REST_CLIENT + "$") && call.name.equals("uri") && call.desc.startsWith("(Ljava/lang/String;")) {
                    pending.add(new Pending(httpMethod != null ? httpMethod : "?", args.get(0), JvmAnalyzer.source(node, m, insn)));
                    httpMethod = null;
                } else if (call.owner.equals(REST_CLIENT + "$ResponseSpec") && call.name.equals("body") && !pending.isEmpty()
                        && args.get(0) instanceof ClassConst c) {
                    pending.get(pending.size() - 1).responseType = c.internalName();
                }
                if (Type.getReturnType(call.desc) != Type.VOID_TYPE) {
                    stack.push(new Other());
                }
            } else if (insn instanceof TypeInsnNode) {
                if (op == Opcodes.ANEWARRAY || op == Opcodes.INSTANCEOF) {
                    pop(stack, 1);
                    stack.push(new Other());
                } else if (op == Opcodes.NEW) {
                    stack.push(new Other());
                }
            } else {
                simple(op, stack);
            }
        }
        return pending;
    }

    private static void simple(int op, Deque<Value> stack) {
        if ((op >= Opcodes.ACONST_NULL && op <= Opcodes.DCONST_1) || op == Opcodes.BIPUSH || op == Opcodes.SIPUSH) {
            stack.push(new Other());
        } else if (op == Opcodes.DUP && !stack.isEmpty()) {
            stack.push(stack.peek());
        } else if (op == Opcodes.POP || (op >= Opcodes.IRETURN && op <= Opcodes.ARETURN) || op == Opcodes.ATHROW) {
            pop(stack, 1);
        } else if (op == Opcodes.AASTORE) {
            pop(stack, 3);
        } else {
            stack.clear();
        }
    }

    private static Value concat(InvokeDynamicInsnNode indy, List<Value> args) {
        String recipe = (String) indy.bsmArgs[0];
        List<Value> parts = new ArrayList<>();
        StringBuilder literal = new StringBuilder();
        int arg = 0;
        int constant = 1;
        for (char c : recipe.toCharArray()) {
            if (c == '\u0001' || c == '\u0002') {
                if (!literal.isEmpty()) {
                    parts.add(new Lit(literal.toString()));
                    literal.setLength(0);
                }
                parts.add(c == '\u0001' ? (arg < args.size() ? args.get(arg++) : new Other()) : new Lit(String.valueOf(indy.bsmArgs[constant++])));
            } else {
                literal.append(c);
            }
        }
        if (!literal.isEmpty()) {
            parts.add(new Lit(literal.toString()));
        }
        return new Concat(parts);
    }

    private void resolve(Pending p, List<Call> calls, List<Unresolved> unresolved) {
        List<Value> parts = p.url instanceof Concat c ? c.parts() : List.of(p.url);
        Value head = parts.get(0);
        String key = null;
        String reason = null;
        if (head instanceof FieldRef f) {
            key = configKey(f).orElse(null);
            if (key == null) {
                reason = "field " + f.name() + " is not bound to a ${property} with @Value";
            }
        } else if (head instanceof Lit lit) {
            Matcher m = PLACEHOLDER.matcher(lit.text());
            if (m.matches()) {
                key = m.group(1);
            } else {
                reason = "hardcoded URL " + JvmAnalyzer.quote(lit.text()) + " is not supported in the MVP";
            }
        } else if (head instanceof Local) {
            reason = "base URL comes from a local variable or parameter";
        } else {
            reason = "base URL expression could not be resolved";
        }
        if (reason != null) {
            unresolved.add(new Unresolved(p.method, reason, p.source));
            return;
        }
        StringBuilder path = new StringBuilder();
        for (Value v : parts.subList(1, parts.size())) {
            path.append(v instanceof Lit lit ? lit.text() : "{}");
        }
        var response = p.responseType == null ? null : schemas.build(new TypeRef(p.responseType, List.of()), Role.CONSUMER);
        calls.add(new Call(p.method, key, JvmAnalyzer.normalizePath(path.toString()), response, p.source));
    }

    private Optional<String> configKey(FieldRef ref) {
        if (!ref.owner().equals(node.name)) {
            return Optional.empty();
        }
        for (FieldNode f : node.fields) {
            if (f.name.equals(ref.name())) {
                Optional<String> key = valueKey(f.visibleAnnotations);
                if (key.isPresent()) {
                    return key;
                }
            }
        }
        for (MethodNode m : node.methods) {
            if (!m.name.equals("<init>")) {
                continue;
            }
            for (AbstractInsnNode insn = m.instructions.getFirst(); insn != null; insn = insn.getNext()) {
                if (insn instanceof FieldInsnNode put && put.getOpcode() == Opcodes.PUTFIELD && put.name.equals(ref.name())
                        && previousReal(insn) instanceof VarInsnNode load && load.getOpcode() == Opcodes.ALOAD) {
                    int param = paramIndex(m, load.var);
                    if (param >= 0 && m.visibleParameterAnnotations != null && param < m.visibleParameterAnnotations.length) {
                        Optional<String> key = valueKey(m.visibleParameterAnnotations[param]);
                        if (key.isPresent()) {
                            return key;
                        }
                    }
                }
            }
        }
        return Optional.empty();
    }

    private static Optional<String> valueKey(List<AnnotationNode> annotations) {
        return ClassIndex.annotation(annotations, VALUE)
                .flatMap(a -> ClassIndex.stringValue(a, "value"))
                .map(PLACEHOLDER::matcher)
                .filter(Matcher::matches)
                .map(m -> m.group(1));
    }

    private static int paramIndex(MethodNode m, int slot) {
        int current = (m.access & Opcodes.ACC_STATIC) != 0 ? 0 : 1;
        Type[] args = Type.getArgumentTypes(m.desc);
        for (int i = 0; i < args.length; i++) {
            if (current == slot) {
                return i;
            }
            current += args[i].getSize();
        }
        return -1;
    }

    private static AbstractInsnNode previousReal(AbstractInsnNode insn) {
        AbstractInsnNode p = insn.getPrevious();
        while (p != null && p.getOpcode() < 0) {
            p = p.getPrevious();
        }
        return p;
    }

    private static void pop(Deque<Value> stack, int n) {
        for (int i = 0; i < n && !stack.isEmpty(); i++) {
            stack.pop();
        }
    }

    private static List<Value> popArgs(Deque<Value> stack, int n) {
        Value[] args = new Value[n];
        for (int i = n - 1; i >= 0; i--) {
            args[i] = stack.isEmpty() ? new Other() : stack.pop();
        }
        return List.of(args);
    }
}
