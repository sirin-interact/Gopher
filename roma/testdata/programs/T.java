import java.lang.classfile.*; import java.lang.constant.*; import java.lang.invoke.*; import java.util.*; import java.util.concurrent.*; import java.nio.file.*; import java.util.stream.*;
public class T {
  record P(int a, String b) {}
  sealed interface S permits A, B {} record A(int x) implements S {} record B(String y) implements S {}
  static String sw(S s){ return switch(s){ case A(int x) when x>3 -> "big"; case A a -> "a"+a; case B b -> b.y(); }; }
  public static void main(String[] q) throws Throwable {
    byte[] c = ClassFile.of().build(ClassDesc.of("Gen"), b -> b.withMethodBody("f", MethodTypeDesc.of(ConstantDescs.CD_int), ClassFile.ACC_PUBLIC|ClassFile.ACC_STATIC, k -> k.bipush(42).ireturn()));
    Class<?> g = MethodHandles.lookup().defineClass(c);
    MethodHandle h = MethodHandles.lookup().findStatic(g, "f", MethodType.methodType(int.class));
    System.out.println((int) h.invokeExact() + sw(new A(5)) + sw(new B("z")) + new P(1,"x") + IntStream.range(0,50).boxed().map(i->i*2).collect(Collectors.toList()).size());
    ExecutorService e = Executors.newFixedThreadPool(4); System.out.println(e.submit(() -> 5).get()); e.shutdown();
    Files.writeString(Path.of("/tmp/roma-t.txt"), "hi"); System.out.println(Files.readString(Path.of("/tmp/roma-t.txt")));
    System.out.println(T.class.getDeclaredMethod("sw", S.class).invoke(null, new A(1)));
    Object p = java.lang.reflect.Proxy.newProxyInstance(T.class.getClassLoader(), new Class<?>[]{Runnable.class}, (x,m,a)->{System.out.println(m);return null;}); ((Runnable)p).run();
    Thread.ofVirtual().start(() -> System.out.println("virtual")).join();
    System.out.println(java.util.regex.Pattern.compile("a+b").matcher("caab").find()+" "+new java.math.BigDecimal("1.5").pow(20)+" "+java.time.LocalDate.of(2024,2,29).getDayOfYear()+String.format("%05d", 42));
  }
}
