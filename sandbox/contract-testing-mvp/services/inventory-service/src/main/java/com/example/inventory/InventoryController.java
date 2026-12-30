package com.example.inventory;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class InventoryController {
    @GetMapping("/inventory/{sku}")
    public StockLevel get(@PathVariable String sku) {
        return new StockLevel(sku, 42, "porto-alegre");
    }
}
