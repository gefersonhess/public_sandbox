package com.example.orders

import org.springframework.context.annotation.Bean
import org.springframework.context.annotation.Configuration
import org.springframework.core.env.Environment
import org.springframework.web.client.RestClient
import org.springframework.web.client.support.RestClientAdapter
import org.springframework.web.service.invoker.HttpServiceProxyFactory
import org.springframework.web.service.invoker.createClient

@Configuration
class ClientConfig {
    @Bean
    fun proxyFactory(env: Environment): HttpServiceProxyFactory =
        HttpServiceProxyFactory.builderFor(RestClientAdapter.create(RestClient.create()))
            .embeddedValueResolver(env::resolveRequiredPlaceholders)
            .build()

    @Bean
    fun userClient(factory: HttpServiceProxyFactory): UserClient = factory.createClient()

    @Bean
    fun inventoryClient(factory: HttpServiceProxyFactory): InventoryClient = factory.createClient()
}
