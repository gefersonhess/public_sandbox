package com.example.contract.jvm;

import com.example.contract.jvm.Model.Schema;
import kotlin.jvm.JvmClassMappingKt;
import kotlin.reflect.KClass;
import kotlin.reflect.KClassifier;
import kotlin.reflect.KFunction;
import kotlin.reflect.KParameter;
import kotlin.reflect.KType;
import kotlin.reflect.KTypeProjection;
import kotlin.reflect.full.KClasses;
import org.objectweb.asm.Opcodes;
import org.objectweb.asm.tree.ClassNode;
import org.objectweb.asm.tree.FieldNode;
import org.objectweb.asm.tree.RecordComponentNode;

import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeMap;

final class SchemaBuilder {
    enum Role { PROVIDER, CONSUMER }

    private static final String YES = "yes";
    private static final String NO = "no";
    private static final String UNKNOWN = "unknown";

    private static final Set<String> STRINGS = Set.of("java/lang/String", "java/lang/CharSequence", "java/util/UUID", "java/net/URI");
    private static final Set<String> INTEGERS = Set.of("java/lang/Integer", "java/lang/Long", "java/lang/Short", "java/lang/Byte", "java/math/BigInteger");
    private static final Set<String> NUMBERS = Set.of("java/lang/Double", "java/lang/Float", "java/math/BigDecimal");
    private static final Set<String> COLLECTIONS = Set.of("java/util/List", "java/util/Set", "java/util/Collection", "java/lang/Iterable", "java/util/ArrayList");

    private final ClassIndex index;
    private final ClassLoader loader;

    SchemaBuilder(ClassIndex index, ClassLoader loader) {
        this.index = index;
        this.loader = loader;
    }

    Schema build(TypeRef type, Role role) {
        return schema(type, role, new HashSet<>());
    }

    private Schema schema(TypeRef t, Role role, Set<String> seen) {
        String n = t.name();
        switch (n) {
            case "I", "J", "S", "B" -> {
                return Schema.of("integer", NO);
            }
            case "D", "F" -> {
                return Schema.of("number", NO);
            }
            case "Z" -> {
                return Schema.of("boolean", NO);
            }
            case "C" -> {
                return Schema.of("string", NO);
            }
            case "[" -> {
                return new Schema("array", UNKNOWN, false, false, null, null, schema(t.arg(0), role, seen));
            }
            case "java/lang/Boolean" -> {
                return Schema.of("boolean", UNKNOWN);
            }
            case "java/util/Map" -> {
                return Schema.of("object", UNKNOWN);
            }
            case "org/springframework/http/ResponseEntity" -> {
                return schema(t.arg(0), role, seen);
            }
            case "java/util/Optional" -> {
                return schema(t.arg(0), role, seen).withNullable(YES);
            }
            default -> {
            }
        }
        if (STRINGS.contains(n) || n.startsWith("java/time/")) {
            return Schema.of("string", UNKNOWN);
        }
        if (INTEGERS.contains(n)) {
            return Schema.of("integer", UNKNOWN);
        }
        if (NUMBERS.contains(n)) {
            return Schema.of("number", UNKNOWN);
        }
        if (COLLECTIONS.contains(n)) {
            return new Schema("array", UNKNOWN, false, false, null, null, schema(t.arg(0), role, seen));
        }
        ClassNode node = index.get(n).orElse(null);
        if (node == null || !seen.add(n)) {
            return Schema.of(node == null ? "unknown" : "object", UNKNOWN);
        }
        try {
            if ((node.access & Opcodes.ACC_ENUM) != 0) {
                return enumSchema(node, role);
            }
            if (ClassIndex.isKotlin(node)) {
                return kotlinObject(node, role, seen);
            }
            return javaObject(node, role, seen);
        } finally {
            seen.remove(n);
        }
    }

    private Schema enumSchema(ClassNode node, Role role) {
        List<String> values = new ArrayList<>();
        for (FieldNode f : node.fields) {
            if ((f.access & Opcodes.ACC_ENUM) != 0) {
                values.add(f.name);
            }
        }
        values.sort(null);
        String nullable = ClassIndex.isKotlin(node) ? NO : UNKNOWN;
        return new Schema("string", nullable, false, role == Role.CONSUMER, values, null, null);
    }

    private Schema javaObject(ClassNode node, Role role, Set<String> seen) {
        TreeMap<String, Schema> props = new TreeMap<>();
        if (node.recordComponents != null) {
            for (RecordComponentNode rc : node.recordComponents) {
                props.put(rc.name, schema(TypeRef.parse(rc.signature != null ? rc.signature : rc.descriptor), role, seen));
            }
        } else {
            for (FieldNode f : node.fields) {
                if ((f.access & (Opcodes.ACC_STATIC | Opcodes.ACC_SYNTHETIC)) == 0) {
                    props.put(f.name, schema(TypeRef.parse(f.signature != null ? f.signature : f.desc), role, seen));
                }
            }
        }
        return new Schema("object", UNKNOWN, false, false, null, props, null);
    }

    private Schema kotlinObject(ClassNode node, Role role, Set<String> seen) {
        KClass<?> kclass;
        try {
            kclass = JvmClassMappingKt.getKotlinClass(Class.forName(node.name.replace('/', '.'), false, loader));
        } catch (ClassNotFoundException | LinkageError e) {
            return Schema.of("unknown", UNKNOWN);
        }
        KFunction<?> ctor = KClasses.getPrimaryConstructor(kclass);
        if (ctor == null) {
            return Schema.of("object", NO);
        }
        TreeMap<String, Schema> props = new TreeMap<>();
        for (KParameter p : ctor.getParameters()) {
            Schema s = kotlinType(p.getType(), role, seen);
            props.put(p.getName(), role == Role.CONSUMER ? s.withStrictNull(!p.getType().isMarkedNullable() && !p.isOptional()) : s);
        }
        return new Schema("object", NO, false, false, null, props, null);
    }

    private Schema kotlinType(KType type, Role role, Set<String> seen) {
        String nullable = type.isMarkedNullable() ? YES : NO;
        KClassifier classifier = type.getClassifier();
        if (!(classifier instanceof KClass<?> k)) {
            return Schema.of("unknown", UNKNOWN);
        }
        Class<?> javaClass = JvmClassMappingKt.getJavaObjectType(k);
        String name = javaClass.getName().replace('.', '/');
        if (COLLECTIONS.contains(name)) {
            List<KTypeProjection> args = type.getArguments();
            KType element = args.isEmpty() ? null : args.get(0).getType();
            Schema items = element == null ? Schema.of("unknown", UNKNOWN) : kotlinType(element, role, seen);
            return new Schema("array", nullable, false, false, null, null, items);
        }
        return schema(new TypeRef(name, List.of()), role, seen).withNullable(nullable);
    }
}
