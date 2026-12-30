package com.example.fixture;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.client.RestClient;
import org.springframework.web.service.annotation.GetExchange;
import org.springframework.web.service.annotation.HttpExchange;

import java.util.List;

enum Size { SMALL, LARGE }

record Part(String code, int count, Size size, List<String> tags) {
}

record NewPart(String code) {
}

@RestController
@RequestMapping("/parts")
class PartController {
    @GetMapping("/{code}")
    ResponseEntity<List<Part>> find(@PathVariable String code) {
        return ResponseEntity.ok(List.of(new Part(code, 1, Size.SMALL, List.of())));
    }

    @PostMapping
    Part create(@RequestBody NewPart part) {
        return new Part(part.code(), 0, Size.LARGE, List.of());
    }

    @RequestMapping(path = "/{code}", method = RequestMethod.DELETE)
    void delete(@PathVariable String code) {
    }
}

@HttpExchange("${catalog.url}/v1")
interface CatalogClient {
    @GetExchange("/items/{id}")
    Part item(@PathVariable String id);
}

@HttpExchange("http://catalog.example.com")
interface HardcodedClient {
    @GetExchange("/items")
    Part items();
}

class SuppliersClient {
    private final RestClient restClient = RestClient.create();

    @Value("${suppliers.url}")
    private String suppliersUrl;

    private String unboundUrl;

    Part supplier(String id) {
        return restClient.get().uri(suppliersUrl + "/suppliers/" + id + "/parts?full=true").retrieve().body(Part.class);
    }

    void unbound() {
        restClient.delete().uri(unboundUrl + "/x").retrieve().toBodilessEntity();
    }

    void literal() {
        restClient.post().uri("http://audit.example.com/events").retrieve().toBodilessEntity();
    }
}
