package com.example.shipping;

enum OrderStatus { CREATED, PAID, SHIPPED }

record OrderView(String id, OrderStatus status) {
}

record Shipment(String orderId, String carrier, String trackingCode) {
}
