package com.example.shipping;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/shipments")
class ShippingController {
    private final OrdersClient orders;

    ShippingController(OrdersClient orders) {
        this.orders = orders;
    }

    @GetMapping("/{orderId}")
    Shipment get(@PathVariable String orderId) {
        OrderView order = orders.fetchOrder(orderId);
        String carrier = order.status() == OrderStatus.SHIPPED ? "correios" : "pending";
        return new Shipment(order.id(), carrier, "BR" + order.id());
    }
}
