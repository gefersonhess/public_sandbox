package com.example.contract.jvm;

import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonPropertyOrder;

import java.util.List;
import java.util.SortedMap;

final class Model {
    private Model() {
    }

    @JsonInclude(JsonInclude.Include.NON_DEFAULT)
    @JsonPropertyOrder({"type", "nullable", "strictNull", "strictEnum", "enum", "properties", "items"})
    record Schema(
            String type,
            String nullable,
            boolean strictNull,
            boolean strictEnum,
            @JsonProperty("enum") List<String> enumValues,
            SortedMap<String, Schema> properties,
            Schema items) {

        static Schema of(String type, String nullable) {
            return new Schema(type, nullable, false, false, null, null, null);
        }

        Schema withNullable(String value) {
            return new Schema(type, value, strictNull, strictEnum, enumValues, properties, items);
        }

        Schema withStrictNull(boolean value) {
            return new Schema(type, nullable, value, strictEnum, enumValues, properties, items);
        }
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record Endpoint(String method, String path, Schema request, Schema response, String source) {
    }

    @JsonInclude(JsonInclude.Include.NON_NULL)
    record Call(String method, String configKey, String path, Schema response, String source) {
    }

    record Unresolved(String method, String reason, String source) {
    }

    record Service(String service, String language, List<Endpoint> provides, List<Call> calls, List<Unresolved> unresolved) {
    }
}
