package com.example.orders

enum class OrderStatus { CREATED, PAID, SHIPPED, CANCELLED }

data class OrderItem(val sku: String, val quantity: Int)

data class OrderResponse(
    val id: String,
    val clientId: String,
    val items: List<OrderItem>,
    val total: Double,
    val status: OrderStatus,
)

data class CreateOrderRequest(val clientId: String, val items: List<OrderItem>)
