package com.example.contract.jvm;

import com.example.contract.jvm.Model.Call;
import com.example.contract.jvm.Model.Endpoint;
import com.example.contract.jvm.Model.Service;
import com.example.contract.jvm.Model.Unresolved;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;

import java.nio.file.Path;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

class JvmAnalyzerTest {
    private static Service service;
    private static final ObjectMapper JSON = new ObjectMapper();

    @BeforeAll
    static void analyzeFixtures() throws Exception {
        service = JvmAnalyzer.analyze(Path.of("target/test-classes/com/example/fixture"), "fixture-service");
    }

    private static Endpoint endpoint(String method, String path) {
        return service.provides().stream()
                .filter(e -> e.method().equals(method) && e.path().equals(path))
                .findFirst()
                .orElseThrow(() -> new AssertionError(method + " " + path + " not in " + service.provides()));
    }

    private static Call call(String configKey) {
        return service.calls().stream()
                .filter(c -> c.configKey().equals(configKey))
                .findFirst()
                .orElseThrow(() -> new AssertionError(configKey + " not in " + service.calls()));
    }

    private static String json(Object o) throws Exception {
        return JSON.writeValueAsString(o);
    }

    private static final String PART_PROVIDER = "{\"type\":\"object\",\"nullable\":\"unknown\",\"properties\":{"
            + "\"code\":{\"type\":\"string\",\"nullable\":\"unknown\"},"
            + "\"count\":{\"type\":\"integer\",\"nullable\":\"no\"},"
            + "\"size\":{\"type\":\"string\",\"nullable\":\"unknown\",\"enum\":[\"LARGE\",\"SMALL\"]},"
            + "\"tags\":{\"type\":\"array\",\"nullable\":\"unknown\",\"items\":{\"type\":\"string\",\"nullable\":\"unknown\"}}}}";

    @Test
    void providerUnwrapsResponseEntityAndListAndAppliesClassPrefix() throws Exception {
        Endpoint find = endpoint("GET", "/parts/{}");
        assertEquals("{\"type\":\"array\",\"nullable\":\"unknown\",\"items\":" + PART_PROVIDER + "}", json(find.response()));
        assertEquals("Fixtures.java:31", find.source());
    }

    @Test
    void providerReadsRequestBody() throws Exception {
        Endpoint create = endpoint("POST", "/parts");
        assertEquals("{\"type\":\"object\",\"nullable\":\"unknown\",\"properties\":{\"code\":{\"type\":\"string\",\"nullable\":\"unknown\"}}}",
                json(create.request()));
        assertEquals(PART_PROVIDER, json(create.response()));
    }

    @Test
    void providerReadsRequestMappingMethodAttribute() {
        endpoint("DELETE", "/parts/{}");
    }

    @Test
    void declarativeClientResolvesPlaceholderAndBasePath() throws Exception {
        Call c = call("catalog.url");
        assertEquals("GET", c.method());
        assertEquals("/v1/items/{}", c.path());
        assertTrue(json(c.response()).contains("\"size\":{\"type\":\"string\",\"nullable\":\"unknown\",\"strictEnum\":true,\"enum\":[\"LARGE\",\"SMALL\"]}"),
                json(c.response()));
    }

    @Test
    void restClientResolvesValueFieldConcatenationAndBodyType() throws Exception {
        Call c = call("suppliers.url");
        assertEquals("GET", c.method());
        assertEquals("/suppliers/{}/parts", c.path());
        assertTrue(json(c.response()).contains("\"code\":{\"type\":\"string\",\"nullable\":\"unknown\"}"), json(c.response()));
    }

    @Test
    void unresolvableBaseUrlsAreReportedWithReasons() {
        List<String> reasons = service.unresolved().stream().map(u -> u.method() + " " + u.reason()).sorted().toList();
        assertEquals(List.of(
                "DELETE field unboundUrl is not bound to a ${property} with @Value",
                "GET @HttpExchange base URL \"http://catalog.example.com\" is not a ${property} placeholder",
                "POST hardcoded URL \"http://audit.example.com/events\" is not supported in the MVP"), reasons);
        assertEquals(2, service.calls().size(), service.calls().toString());
        assertTrue(service.unresolved().stream().map(Unresolved::source).allMatch(s -> s.startsWith("Fixtures.java")));
    }
}
