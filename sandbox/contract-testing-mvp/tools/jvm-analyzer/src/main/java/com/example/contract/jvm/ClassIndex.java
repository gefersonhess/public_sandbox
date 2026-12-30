package com.example.contract.jvm;

import org.objectweb.asm.ClassReader;
import org.objectweb.asm.tree.AnnotationNode;
import org.objectweb.asm.tree.ClassNode;

import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.TreeMap;
import java.util.stream.Stream;

final class ClassIndex {
    private final Map<String, ClassNode> classes = new TreeMap<>();

    static ClassIndex load(Path classesDir) throws IOException {
        ClassIndex index = new ClassIndex();
        try (Stream<Path> files = Files.walk(classesDir)) {
            for (Path p : files.filter(f -> f.toString().endsWith(".class")).toList()) {
                try (InputStream in = Files.newInputStream(p)) {
                    ClassNode node = new ClassNode();
                    new ClassReader(in).accept(node, 0);
                    index.classes.put(node.name, node);
                }
            }
        }
        return index;
    }

    Collection<ClassNode> all() {
        return classes.values();
    }

    Optional<ClassNode> get(String internalName) {
        return Optional.ofNullable(classes.get(internalName));
    }

    static boolean isKotlin(ClassNode node) {
        return annotation(node.visibleAnnotations, "Lkotlin/Metadata;").isPresent();
    }

    static Optional<AnnotationNode> annotation(List<AnnotationNode> annotations, String desc) {
        if (annotations == null) {
            return Optional.empty();
        }
        return annotations.stream().filter(a -> a.desc.equals(desc)).findFirst();
    }

    static Optional<String> stringValue(AnnotationNode a, String... names) {
        if (a.values == null) {
            return Optional.empty();
        }
        for (String name : names) {
            for (int i = 0; i < a.values.size(); i += 2) {
                if (!a.values.get(i).equals(name)) {
                    continue;
                }
                Object v = a.values.get(i + 1);
                if (v instanceof String s) {
                    return Optional.of(s);
                }
                if (v instanceof List<?> list && !list.isEmpty() && list.get(0) instanceof String s) {
                    return Optional.of(s);
                }
            }
        }
        return Optional.empty();
    }

    static List<String> enumValues(AnnotationNode a, String name) {
        List<String> out = new ArrayList<>();
        if (a.values == null) {
            return out;
        }
        for (int i = 0; i < a.values.size(); i += 2) {
            if (a.values.get(i).equals(name) && a.values.get(i + 1) instanceof List<?> list) {
                for (Object item : list) {
                    if (item instanceof String[] pair) {
                        out.add(pair[1]);
                    }
                }
            }
        }
        return out;
    }
}
