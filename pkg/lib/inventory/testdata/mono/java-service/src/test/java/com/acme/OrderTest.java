package com.acme;

import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;

class OrderTest {
    /** @ac AC-1 */
    @Test
    void storesOrder() {
        new Order().store();
    }

    @Tag("smoke")
    @Test
    void totalIncludesTax() {
        // @ac AC-2
        new Order().total();
    }
}
