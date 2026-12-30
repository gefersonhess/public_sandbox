# Contract testing MVP: static analysis

This MVP checks whether static analysis alone can recover each service's endpoints and outgoing calls with enough detail to validate contracts between microservices. Nothing runs or deploys. Services are compiled and their code or bytecode is analyzed.

## Layout

| Path | What |
| --- | --- |
| [`docs/01-scenario.md`](docs/01-scenario.md) | The five services and their endpoints |
| [`docs/02-communication.md`](docs/02-communication.md) | How the services call each other, compatibility rules, the four seeded breaks and one warning |
| [`expected/communication.json`](expected/communication.json) | Doc 02 in machine-readable form, used by the validator |
| `services/` | `users-service`, `billing-service` (Go); `orders-service` (Kotlin, Spring Boot); `inventory-service`, `shipping-service` (Java, Spring Boot) |
| `platform/dns.json` | Host → service map, standing in for the DNS repo and VirtualService names |
| `tools/goanalyzer` | Go analyzer: standard library `go/parser` + `go/types` |
| `tools/jvm-analyzer` | JVM analyzer for Java and Kotlin: ASM bytecode analysis + kotlin-reflect for Kotlin nullability |
| `tools/check` | Validator: resolves calls to providers, diffs schemas, compares everything against `expected/` |
| [`out/`](out) | Analyzer output per service and [`out/report.md`](out/report.md) from the last run |

## Run

Requires Go 1.24+, JDK 21 and Maven, with access to Maven Central.

```sh
./run.sh
```

It compiles every service, runs the matching analyzer, writes `out/<service>.json`, then runs the validator. The validator writes `out/report.md` and exits 1 on any MISMATCH, meaning extracted edges, fields, unresolved calls or findings differ from `expected/communication.json`. Seeded contract breaks are expected findings, so they don't fail the run.

Tests:

```sh
(cd tools && go test ./...)
(cd tools/jvm-analyzer && mvn -q test)
```

## How each analyzer works

**Go** (`tools/goanalyzer`)

- Type-checks the package with `go/types`.
- Providers: `ServeMux.HandleFunc("GET /path/{x}", handler)`. The response type is whatever the handler passes to `json.Encoder.Encode`.
- Consumers: `http.NewRequest[WithContext]` and `http.Get`/`Post`. The URL expression is folded into constants, `os.Getenv(KEY)` and path parameters, following single-assignment locals. The response type comes from the next `json.Decoder.Decode` or `json.Unmarshal` target in the same function.
- Nullability: a pointer or an `omitempty` tag means nullable. Enums are named string types with constants.

**JVM** (`tools/jvm-analyzer`)

- Reads `target/classes` with ASM. Spring annotations are matched by descriptor, so the analyzer doesn't need Spring on its classpath.
- Providers: `@RestController` with class-level `@RequestMapping` and method `@GetMapping`, `@PostMapping`, … The response comes from the generic return type, with `ResponseEntity` and `Optional` unwrapped. The request comes from `@RequestBody`.
- Declarative consumers: `@HttpExchange("${prop}")` interfaces with `@GetExchange`, … methods.
- Imperative consumers: `RestClient.get().uri(...).retrieve().body(X.class)` chains. A small symbolic operand stack follows field loads, string concatenation (`makeConcatWithConstants`) and class constants. The base URL field is traced to `@Value("${prop}")` on the field or on the constructor parameter assigned to it.
- Kotlin DTOs: kotlin-reflect reads the primary constructor parameters, `?` types and defaults. A non-null parameter without a default is strict for consumers.
- Java DTOs: records or fields. Primitives are non-null, references are unknown, and enums reject unknown values (Jackson's default).

## Known limits

- **Jackson annotations and global config are ignored.** `@JsonProperty`, naming strategies and `@JsonInclude` all change the wire format without being seen (gap 20 in the design doc). This is the most likely source of wrong results on real code.
- Go analysis has no SSA. A URL assembled across functions, or from a struct field, is reported as unresolved instead of guessed.
- The `RestClient` scanner follows straight-line code only. A branch clears its state, and that call is dropped silently.
- Kotlin interface methods carry no line numbers, so declarative call sites show as `File.kt#method`.
- Java providers report reference-type nullability as unknown. Every Kotlin consumer of a Java provider produces warnings.
- No headers, query parameters, status codes or error bodies. No path routing or rewrites in DNS.
