package com.example.orders

import org.springframework.web.bind.annotation.PathVariable
import org.springframework.web.service.annotation.GetExchange
import org.springframework.web.service.annotation.HttpExchange

data class UserDto(val id: String, val name: String, val phone: String)

data class StockDto(val sku: String, val available: Int)

@HttpExchange(url = "\${users.url}")
interface UserClient {
    @GetExchange("/users/{id}")
    fun getUser(@PathVariable id: String): UserDto
}

@HttpExchange(url = "\${inventory.url}")
interface InventoryClient {
    @GetExchange("/inventory/{sku}")
    fun getStock(@PathVariable sku: String): StockDto
}
