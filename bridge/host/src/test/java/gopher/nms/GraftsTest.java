package gopher.nms;

import org.junit.jupiter.api.Test;

class GraftsTest {
    @Test
    void everyLineNamesAMethodThatExists() {
        new Grafts().check();
    }
}
