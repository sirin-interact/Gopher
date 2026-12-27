package gopher.extractor;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.zip.CRC32;

/** Writes a pack in the little-endian GVPK container. */
final class PackEncoder {
    private static final int FORMAT = 1;
    private static final int HEADER = 32;
    private static final int UINT8 = 1, UINT16 = 2, UINT32 = 3, INT32 = 4, INT64 = 5, FLOAT32 = 6, FLOAT64 = 7, STRING = 8;
    private static final int LIST = 0x80;

    private PackEncoder() {
    }

    static byte[] encode(Pack pack) {
        Output body = new Output();
        body.zeros(HEADER);
        Output directory = new Output();
        directory.u32(pack.tables.size());
        for (Pack.Table table : pack.tables.values()) {
            directory.name(table.name);
            directory.u32(table.rows);
            directory.u32(table.columns.size());
            for (Pack.Column column : table.columns.values()) {
                write(column, body, directory);
            }
        }
        body.align();
        int stringsAt = body.size;
        writeStrings(pack, body);
        body.align();
        int directoryAt = body.size;
        body.raw(directory.toByteArray());
        byte[] out = body.toByteArray();
        CRC32 crc = new CRC32();
        crc.update(out, HEADER, out.length - HEADER);
        ByteBuffer.wrap(out).order(ByteOrder.LITTLE_ENDIAN)
            .put("GVPK".getBytes(StandardCharsets.US_ASCII))
            .putInt(FORMAT)
            .putInt(stringsAt)
            .putInt(directoryAt)
            .putInt(out.length)
            .putInt((int) crc.getValue());
        return out;
    }

    private static void write(Pack.Column column, Output body, Output directory) {
        int type = physicalType(column);
        directory.name(column.name);
        directory.u8(column.list ? type | LIST : type);
        long offsetsAt = 0;
        if (column.list) {
            body.align();
            offsetsAt = body.size;
            for (int row = 0; row <= column.rows; row++) {
                body.u32(column.offsets[row]);
            }
        }
        body.align();
        directory.u64(offsetsAt);
        directory.u64(body.size);
        directory.u32(column.count);
        for (int i = 0; i < column.count; i++) {
            long value = column.values[i];
            switch (type) {
                case UINT8 -> body.u8((int) value);
                case UINT16 -> body.u16((int) value);
                case INT64, FLOAT64 -> body.u64(value);
                default -> body.u32((int) value);
            }
        }
    }

    private static int physicalType(Pack.Column column) {
        return switch (column.kind) {
            case INT32 -> INT32;
            case INT64 -> INT64;
            case FLOAT32 -> FLOAT32;
            case FLOAT64 -> FLOAT64;
            case STRING -> STRING;
            case UINT -> {
                long max = Arrays.stream(column.values, 0, column.count).max().orElse(0);
                yield max < 0x100 ? UINT8 : max < 0x10000 ? UINT16 : UINT32;
            }
        };
    }

    private static void writeStrings(Pack pack, Output body) {
        Output text = new Output();
        body.u32(pack.strings.size());
        for (String s : pack.strings) {
            body.u32(text.size);
            text.raw(s.getBytes(StandardCharsets.UTF_8));
        }
        body.u32(text.size);
        body.raw(text.toByteArray());
    }

    private static final class Output {
        private byte[] buffer = new byte[1 << 16];
        private int size;

        private void reserve(int more) {
            if (size + more > buffer.length) {
                buffer = Arrays.copyOf(buffer, Math.max(buffer.length * 2, size + more));
            }
        }

        private void little(long value, int bytes) {
            reserve(bytes);
            for (int i = 0; i < bytes; i++) {
                buffer[size++] = (byte) (value >> 8 * i);
            }
        }

        void u8(int value) {
            little(value, 1);
        }

        void u16(int value) {
            little(value, 2);
        }

        void u32(int value) {
            little(value, 4);
        }

        void u64(long value) {
            little(value, 8);
        }

        void raw(byte[] bytes) {
            reserve(bytes.length);
            System.arraycopy(bytes, 0, buffer, size, bytes.length);
            size += bytes.length;
        }

        void name(String text) {
            byte[] bytes = text.getBytes(StandardCharsets.UTF_8);
            if (bytes.length > 0xff) {
                throw new IllegalArgumentException("name too long: " + text);
            }
            u8(bytes.length);
            raw(bytes);
        }

        void zeros(int count) {
            reserve(count);
            size += count;
        }

        void align() {
            zeros(-size & 7);
        }

        byte[] toByteArray() {
            return Arrays.copyOf(buffer, size);
        }
    }
}
