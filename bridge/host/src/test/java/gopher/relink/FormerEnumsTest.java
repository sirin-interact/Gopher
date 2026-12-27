package gopher.relink;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.time.DayOfWeek;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

/** The replacements must behave like the originals for types that still are enums. */
class FormerEnumsTest {
    @Test
    void setsKeepTheOrderOfTheConstants() {
        FormerEnumSet days = FormerEnumSet.of(DayOfWeek.SUNDAY, DayOfWeek.MONDAY);
        assertEquals(List.of(DayOfWeek.MONDAY, DayOfWeek.SUNDAY), List.copyOf(days));
        assertEquals(5, FormerEnumSet.complementOf(days).size());
        assertEquals(3, FormerEnumSet.range(DayOfWeek.MONDAY, DayOfWeek.WEDNESDAY).size());
        assertEquals(7, FormerEnumSet.allOf(DayOfWeek.class).size());
        assertFalse(days.contains("MONDAY"));
        FormerEnumSet copy = FormerEnumSet.copyOf(days);
        copy.clear();
        assertEquals(2, days.size());
        assertThrows(IllegalArgumentException.class, () -> FormerEnumSet.copyOf(List.of()));
        assertThrows(NullPointerException.class, () -> days.add(null));
    }

    @Test
    @SuppressWarnings("unchecked")
    void mapsKeepTheOrderOfTheConstants() {
        FormerEnumMap map = new FormerEnumMap(DayOfWeek.class);
        assertNull(FormerEnums.put(map, DayOfWeek.SUNDAY, 7));
        map.put(DayOfWeek.MONDAY, 1);
        assertEquals(7, FormerEnums.put(map, DayOfWeek.SUNDAY, 8));
        assertEquals("{MONDAY=1, SUNDAY=8}", map.toString());
        assertEquals(Map.of(DayOfWeek.MONDAY, 1, DayOfWeek.SUNDAY, 8), map);
        assertNull(map.get("MONDAY"));
        FormerEnumMap copy = map.clone();
        copy.remove(DayOfWeek.MONDAY);
        assertTrue(map.containsKey(DayOfWeek.MONDAY));
    }

    @Test
    void enumMethodsWorkOnRealEnums() {
        assertEquals("MONDAY", FormerEnums.name(DayOfWeek.MONDAY));
        assertEquals(6, FormerEnums.ordinal(DayOfWeek.SUNDAY));
        assertEquals(DayOfWeek.FRIDAY, FormerEnums.valueOf(DayOfWeek.class, "FRIDAY"));
        assertEquals(DayOfWeek.class, FormerEnums.getDeclaringClass(DayOfWeek.FRIDAY));
        assertThrows(IllegalArgumentException.class, () -> FormerEnums.valueOf(DayOfWeek.class, "NODAY"));
        assertThrows(IllegalArgumentException.class, () -> FormerEnums.valueOf(String.class, "NODAY"));
    }
}
