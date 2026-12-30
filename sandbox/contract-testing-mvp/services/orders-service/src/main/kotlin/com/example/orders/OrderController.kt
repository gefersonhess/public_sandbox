package com.example.orders

import org.springframework.web.bind.annotation.GetMapping
import org.springframework.web.bind.annotation.PathVariable
import org.springframework.web.bind.annotation.PostMapping
import org.springframework.web.bind.annotation.RequestBody
import org.springframework.web.bind.annotation.RequestMapping
import org.springframework.web.bind.annotation.RestController

@RestController
@RequestMapping("/orders")
class OrderController(private val users: UserClient, private val inventory: InventoryClient) {
    @GetMapping("/{id}")
    fun get(@PathVariable id: String): OrderResponse =
        OrderResponse(id, "client-1", listOf(OrderItem("sku-1", 1)), 10.5, OrderStatus.CREATED)

    @PostMapping
    fun create(@RequestBody request: CreateOrderRequest): OrderResponse {
        users.getUser(request.clientId)
        val total = request.items.sumOf { inventory.getStock(it.sku).available.coerceAtMost(it.quantity) * 10.0 }
        return OrderResponse("order-1", request.clientId, request.items, total, OrderStatus.CREATED)
    }
}
