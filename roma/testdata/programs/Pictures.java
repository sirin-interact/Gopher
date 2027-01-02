import java.awt.*; import java.awt.geom.*; import java.awt.image.*; import java.util.*; import javax.imageio.*;
/** Pictures in memory, where the result is the same to the last bit. */
public class Pictures {
  interface W { Object run() throws Throwable; }
  static void t(String k,W w){ try { System.out.println(k+": "+w.run()); } catch(Throwable e){ System.out.println(k+": FAIL "+e); StackTraceElement[] s=e.getStackTrace(); for(int i=0;i<Math.min(6,s.length);i++) System.out.println("    "+s[i]); } }
  static long sum(BufferedImage i){ long h=0; for(int y=0;y<i.getHeight();y++) for(int x=0;x<i.getWidth();x++) h=h*31+i.getRGB(x,y); return h; }
  interface D { void draw(Graphics2D g) throws Exception; }
  static Object d(int type,D d) throws Exception { var i=new BufferedImage(64,48,type); var g=i.createGraphics(); d.draw(g); g.dispose(); return sum(i); }
  public static void main(String[] a) throws Exception { System.setProperty("java.awt.headless","true");
    for(int type: new int[]{1,2,3,4,5,6}){ int q=type;
      t("fill"+q,()->d(q,g->{ g.setColor(Color.RED); g.fillRect(3,3,20,20); g.setColor(new Color(10,200,30)); g.fillRect(-5,40,200,3); }));
      t("line"+q,()->d(q,g->{ g.setColor(Color.YELLOW); g.drawLine(0,0,63,47); g.drawLine(10,40,60,2); g.drawRect(5,6,30,20); })); }
    t("alpha",()->d(2,g->{ g.setColor(new Color(255,0,0,128)); g.fillRect(0,0,40,40); g.setColor(new Color(0,0,255,100)); g.fillRect(20,20,40,40); }));
    t("composite",()->d(2,g->{ g.setColor(Color.GREEN); g.fillRect(0,0,64,48); g.setComposite(AlphaComposite.getInstance(AlphaComposite.SRC_OVER,0.5f)); g.setColor(Color.BLACK); g.fillRect(10,10,20,20); g.setComposite(AlphaComposite.Clear); g.fillRect(15,15,5,5); }));
    BufferedImage s=new BufferedImage(16,16,2); for(int i=0;i<256;i++) s.setRGB(i%16,i/16,0xff000000|i*0x010307); BufferedImage r=new BufferedImage(8,8,1); for(int i=0;i<64;i++) r.setRGB(i%8,i/8,i*0x030201);
    t("drawImage",()->d(1,g->g.drawImage(s,5,5,null))); t("drawImageRgb",()->d(2,g->g.drawImage(r,5,5,null)));
    t("scaled",()->d(1,g->g.drawImage(s,0,0,48,48,null))); 
    t("part",()->d(2,g->g.drawImage(s,10,10,42,42,8,8,16,16,null)));
    t("oval",()->d(1,g->{ g.setColor(Color.WHITE); g.fillOval(5,5,30,30); g.drawOval(20,10,20,20); })); t("polygon",()->d(1,g->{ g.setColor(Color.CYAN); g.fillPolygon(new int[]{5,40,20},new int[]{5,10,40},3); g.drawPolyline(new int[]{1,60,30},new int[]{1,20,45},3); }));
    t("shape",()->d(2,g->{ g.setColor(Color.PINK); g.fill(new RoundRectangle2D.Double(4,4,40,30,10,10)); g.setStroke(new BasicStroke(3)); g.draw(new Line2D.Double(0,40,60,5)); }));
    
    t("gradient",()->d(1,g->{ g.setPaint(new GradientPaint(0,0,Color.RED,60,40,Color.BLUE)); g.fillRect(0,0,64,48); })); t("clip",()->d(1,g->{ g.setClip(new Ellipse2D.Double(5,5,40,30)); g.setColor(Color.ORANGE); g.fillRect(0,0,64,48); }));
    t("rotate",()->d(2,g->{ g.rotate(0.5,20,20); g.drawImage(s,10,10,null); })); 
    t("affineOp",()->sum(new AffineTransformOp(AffineTransform.getScaleInstance(2,2),AffineTransformOp.TYPE_NEAREST_NEIGHBOR).filter(s,null))); 
     t("getScaled",()->{ var z=s.getScaledInstance(8,8,Image.SCALE_SMOOTH); var i=new BufferedImage(8,8,2); var g=i.createGraphics(); g.drawImage(z,0,0,null); g.dispose(); return sum(i); });
    for(String f: new String[]{"png","bmp","gif","jpg"}) t(f,()->{ var i=new BufferedImage(20,10,1); for(int k=0;k<200;k++) i.setRGB(k%20,k/20,(k/50)*0x404040); var o=new java.io.ByteArrayOutputStream(); boolean ok=ImageIO.write(i,f,o); var j=ImageIO.read(new java.io.ByteArrayInputStream(o.toByteArray())); return ok+" "+j.getWidth()+" "+(f.equals("jpg")?((j.getRGB(3,3)&255)<8):sum(j)); });
      System.exit(0); }
}
