package com.example.shipping;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClient;

@Component
class OrdersClient {
    private final RestClient restClient = RestClient.create();
    private final String ordersUrl;

    OrdersClient(@Value("${orders.url}") String ordersUrl) {
        this.ordersUrl = ordersUrl;
    }

    OrderView fetchOrder(String id) {
        return restClient.get()
                .uri(ordersUrl + "/orders/{id}", id)
                .retrieve()
                .body(OrderView.class);
    }
}
