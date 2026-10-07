package svc;

import svc.util.Helper;

public class OrderService {
    public int total(int cents) {
        return Helper.tax(cents);
    }

    private static String name() {
        return "x";
    }
}
