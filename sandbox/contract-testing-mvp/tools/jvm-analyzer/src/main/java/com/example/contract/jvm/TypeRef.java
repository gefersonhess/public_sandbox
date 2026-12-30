package com.example.contract.jvm;

import java.util.ArrayList;
import java.util.List;

record TypeRef(String name, List<TypeRef> args) {
    static final TypeRef UNKNOWN = new TypeRef("java/lang/Object", List.of());

    static TypeRef arrayOf(TypeRef element) {
        return new TypeRef("[", List.of(element));
    }

    TypeRef arg(int i) {
        return i < args.size() ? args.get(i) : UNKNOWN;
    }

    static TypeRef parse(String signature) {
        return new Parser(signature).type();
    }

    static List<TypeRef> parseMethodParams(String signature) {
        Parser p = new Parser(signature);
        p.skipFormals();
        p.expect('(');
        List<TypeRef> out = new ArrayList<>();
        while (p.peek() != ')') {
            out.add(p.type());
        }
        return out;
    }

    static TypeRef parseMethodReturn(String signature) {
        Parser p = new Parser(signature);
        p.skipFormals();
        p.expect('(');
        while (p.peek() != ')') {
            p.type();
        }
        p.expect(')');
        return p.type();
    }

    private static final class Parser {
        private final String s;
        private int i;

        Parser(String s) {
            this.s = s;
        }

        char peek() {
            return s.charAt(i);
        }

        void expect(char c) {
            if (s.charAt(i) != c) {
                throw new IllegalArgumentException("expected '" + c + "' at " + i + " in " + s);
            }
            i++;
        }

        void skipFormals() {
            if (peek() != '<') {
                return;
            }
            int depth = 0;
            do {
                char c = s.charAt(i++);
                if (c == '<') {
                    depth++;
                } else if (c == '>') {
                    depth--;
                }
            } while (depth > 0);
        }

        TypeRef type() {
            char c = s.charAt(i++);
            switch (c) {
                case 'L':
                    return classType();
                case '[':
                    return arrayOf(type());
                case 'T':
                    i = s.indexOf(';', i) + 1;
                    return UNKNOWN;
                case '*':
                    return UNKNOWN;
                case '+':
                case '-':
                    return type();
                default:
                    return new TypeRef(String.valueOf(c), List.of());
            }
        }

        private TypeRef classType() {
            StringBuilder name = new StringBuilder();
            List<TypeRef> args = new ArrayList<>();
            while (true) {
                char c = s.charAt(i++);
                if (c == ';') {
                    return new TypeRef(name.toString(), args);
                }
                if (c == '<') {
                    args = new ArrayList<>();
                    while (peek() != '>') {
                        args.add(type());
                    }
                    i++;
                } else if (c == '.') {
                    name.append('$');
                } else {
                    name.append(c);
                }
            }
        }
    }
}
