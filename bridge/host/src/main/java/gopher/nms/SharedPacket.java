package gopher.nms;

import io.netty.buffer.AbstractReferenceCountedByteBuf;
import io.netty.buffer.ByteBuf;
import io.netty.buffer.ByteBufAllocator;
import io.netty.buffer.Unpooled;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.channels.FileChannel;
import java.nio.channels.GatheringByteChannel;
import java.nio.channels.ScatteringByteChannel;

/**
 * A writable Netty buffer with copy-on-write storage. All slices and duplicates
 * refer back to this buffer, including ones retained after the ticket expires.
 * Neither unwrap() nor a bulk read may expose the dictionary to a plugin.
 */
final class SharedPacket extends AbstractReferenceCountedByteBuf {
    private final ByteBufAllocator allocator;
    private volatile byte[] shared;
    private volatile ByteBuf data;

    SharedPacket(ByteBufAllocator allocator, byte[] bytes) {
        super(Integer.MAX_VALUE);
        this.allocator = allocator;
        shared = bytes;
        data = Unpooled.wrappedBuffer(bytes);
        writerIndex(bytes.length);
    }

    boolean shares(byte[] bytes) {
        return shared == bytes;
    }

    /** Comparing this array cannot force a copy or expose a dictionary slot. */
    boolean hasPrivateArray() {
        return shared == null && data.hasArray();
    }

    private ByteBuf writable() {
        ensureAccessible();
        if (shared != null) {
            detach();
        }
        return data;
    }

    /** Plugins may read on several threads at once, and even array() is reading. Those that still use the old view can go on. */
    private synchronized void detach() {
        byte[] bytes = shared;
        if (bytes != null) {
            data = allocator.heapBuffer(bytes.length).writeBytes(bytes);
            shared = null;
        }
    }

    @Override
    protected void deallocate() {
        shared = null;
        data.release();
    }

    @Override
    public int capacity() {
        return data.capacity();
    }

    @Override
    public ByteBuf capacity(int capacity) {
        checkNewCapacity(capacity);
        if (capacity != capacity()) {
            writable().capacity(capacity);
            trimIndicesToCapacity(capacity);
        }
        return this;
    }

    @Override
    public ByteBufAllocator alloc() {
        return allocator;
    }

    @Override
    public ByteOrder order() {
        return ByteOrder.BIG_ENDIAN;
    }

    @Override
    public ByteBuf unwrap() {
        return null;
    }

    @Override
    public boolean isDirect() {
        return false;
    }

    @Override
    public boolean hasMemoryAddress() {
        return false;
    }

    @Override
    public long memoryAddress() {
        throw new UnsupportedOperationException();
    }

    @Override
    public boolean hasArray() {
        return true;
    }

    @Override
    public byte[] array() {
        return writable().array();
    }

    @Override
    public int arrayOffset() {
        return writable().arrayOffset();
    }

    @Override
    public int nioBufferCount() {
        return 1;
    }

    @Override
    public ByteBuffer nioBuffer(int index, int length) {
        return writable().nioBuffer(index, length);
    }

    @Override
    public ByteBuffer[] nioBuffers(int index, int length) {
        return writable().nioBuffers(index, length);
    }

    @Override
    public ByteBuffer internalNioBuffer(int index, int length) {
        return writable().internalNioBuffer(index, length);
    }

    @Override
    public ByteBuf copy(int index, int length) {
        checkIndex(index, length);
        return allocator.heapBuffer(length).writeBytes(data, index, length);
    }

    @Override
    protected byte _getByte(int index) {
        return data.getByte(index);
    }

    @Override
    protected short _getShort(int index) {
        return data.getShort(index);
    }

    @Override
    protected short _getShortLE(int index) {
        return data.getShortLE(index);
    }

    @Override
    protected int _getUnsignedMedium(int index) {
        return data.getUnsignedMedium(index);
    }

    @Override
    protected int _getUnsignedMediumLE(int index) {
        return data.getUnsignedMediumLE(index);
    }

    @Override
    protected int _getInt(int index) {
        return data.getInt(index);
    }

    @Override
    protected int _getIntLE(int index) {
        return data.getIntLE(index);
    }

    @Override
    protected long _getLong(int index) {
        return data.getLong(index);
    }

    @Override
    protected long _getLongLE(int index) {
        return data.getLongLE(index);
    }

    @Override
    protected void _setByte(int index, int value) {
        writable().setByte(index, value);
    }

    @Override
    protected void _setShort(int index, int value) {
        writable().setShort(index, value);
    }

    @Override
    protected void _setShortLE(int index, int value) {
        writable().setShortLE(index, value);
    }

    @Override
    protected void _setMedium(int index, int value) {
        writable().setMedium(index, value);
    }

    @Override
    protected void _setMediumLE(int index, int value) {
        writable().setMediumLE(index, value);
    }

    @Override
    protected void _setInt(int index, int value) {
        writable().setInt(index, value);
    }

    @Override
    protected void _setIntLE(int index, int value) {
        writable().setIntLE(index, value);
    }

    @Override
    protected void _setLong(int index, long value) {
        writable().setLong(index, value);
    }

    @Override
    protected void _setLongLE(int index, long value) {
        writable().setLongLE(index, value);
    }

    @Override
    public ByteBuf getBytes(int index, ByteBuf dst, int dstIndex, int length) {
        checkDstIndex(index, length, dstIndex, dst.capacity());
        dst.setBytes(dstIndex, data.nioBuffer(index, length).asReadOnlyBuffer());
        return this;
    }

    @Override
    public ByteBuf getBytes(int index, byte[] dst, int dstIndex, int length) {
        data.getBytes(index, dst, dstIndex, length);
        return this;
    }

    @Override
    public ByteBuf getBytes(int index, ByteBuffer dst) {
        data.getBytes(index, dst);
        return this;
    }

    @Override
    public ByteBuf getBytes(int index, OutputStream dst, int length) throws IOException {
        // OutputStream.write receives a mutable byte[].
        writable().getBytes(index, dst, length);
        return this;
    }

    @Override
    public int getBytes(int index, GatheringByteChannel dst, int length) throws IOException {
        return dst.write(data.nioBuffer(index, length).asReadOnlyBuffer());
    }

    @Override
    public int getBytes(int index, FileChannel dst, long position, int length) throws IOException {
        return dst.write(data.nioBuffer(index, length).asReadOnlyBuffer(), position);
    }

    @Override
    public ByteBuf setBytes(int index, ByteBuf src, int srcIndex, int length) {
        writable().setBytes(index, src, srcIndex, length);
        return this;
    }

    @Override
    public ByteBuf setBytes(int index, byte[] src, int srcIndex, int length) {
        writable().setBytes(index, src, srcIndex, length);
        return this;
    }

    @Override
    public ByteBuf setBytes(int index, ByteBuffer src) {
        writable().setBytes(index, src);
        return this;
    }

    @Override
    public int setBytes(int index, InputStream src, int length) throws IOException {
        return writable().setBytes(index, src, length);
    }

    @Override
    public int setBytes(int index, ScatteringByteChannel src, int length) throws IOException {
        return writable().setBytes(index, src, length);
    }

    @Override
    public int setBytes(int index, FileChannel src, long position, int length) throws IOException {
        return writable().setBytes(index, src, position, length);
    }
}
