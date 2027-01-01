import java.util.zip.*; import java.io.*; import java.util.*;
public class Z { public static void main(String[] a) throws Exception {
 byte[] d=new byte[300000]; Random r=new Random(5); for(int i=0;i<d.length;i++) d[i]=(byte)(r.nextInt(6)*r.nextInt(5));
 for(int l=-1;l<=9;l++) for(boolean raw: new boolean[]{false,true}) { Deflater f=new Deflater(l,raw); f.setInput(d); f.finish(); ByteArrayOutputStream o=new ByteArrayOutputStream(); byte[] b=new byte[777]; while(!f.finished()) o.write(b,0,f.deflate(b)); 
  Inflater n=new Inflater(raw); byte[] z=o.toByteArray(); int p=0; ByteArrayOutputStream u=new ByteArrayOutputStream(); while(!n.finished()){ if(n.needsInput()){int k=Math.min(1000,z.length-p); n.setInput(z,p,k); p+=k;} u.write(b,0,n.inflate(b)); }
  System.out.println(l+" "+raw+" "+Arrays.equals(d,u.toByteArray())+" "+(n.getTotalIn()==z.length)+" "+n.getAdler()+" "+f.getAdler()); n.end(); f.end(); }
 ByteArrayOutputStream o=new ByteArrayOutputStream(); try(GZIPOutputStream g=new GZIPOutputStream(o)){g.write(d);} System.out.println(Arrays.equals(d,new GZIPInputStream(new ByteArrayInputStream(o.toByteArray())).readAllBytes()));
 o=new ByteArrayOutputStream(); try(ZipOutputStream g=new ZipOutputStream(o)){ for(int i=0;i<20;i++){g.putNextEntry(new ZipEntry("e"+i)); g.write(d,0,i*1000); g.closeEntry();}} File f=File.createTempFile("xyz",".zip"); try(FileOutputStream w=new FileOutputStream(f)){w.write(o.toByteArray());}
 try(ZipFile z=new ZipFile(f)){ long s=0; for(var e: Collections.list(z.entries())) s+=z.getInputStream(e).readAllBytes().length; System.out.println(s);} f.delete();
 try { new InflaterInputStream(new ByteArrayInputStream(new byte[]{1,2,3})).read(); } catch(ZipException e){System.out.println(e.getMessage());}
}}
