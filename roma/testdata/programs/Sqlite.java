import java.io.*;
import java.nio.file.*;
import java.sql.*;
import java.util.*;
import org.sqlite.*;

/** The driver for SQLite that the server gives to plugins, with everything that it asks C for. */
public class Sqlite {
    static void s(String l, Object o) { System.out.println(l + ": " + o); }
    interface Work { void run() throws Exception; }
    static void err(String l, Work w) {
        try { w.run(); s(l, "nothing"); }
        catch (SQLException e) { s(l, e.getClass().getSimpleName() + " " + e.getErrorCode() + " " + e.getMessage()); }
        catch (Exception e) { s(l, e.getClass().getName() + " " + e.getMessage()); }
    }
    static void rows(String l, ResultSet r) throws SQLException {
        int n = r.getMetaData().getColumnCount(), k = 0;
        while (r.next()) {
            StringBuilder b = new StringBuilder();
            for (int i = 1; i <= n; i++) { Object o = r.getObject(i); b.append(i > 1 ? " | " : "").append(o instanceof byte[] x ? Arrays.toString(x) : o).append(o == null ? "" : " " + o.getClass().getSimpleName()); }
            s(l + "." + k++, b);
        }
        r.close();
    }

    public static void main(String[] a) throws Exception {
        Path dir = Files.createTempDirectory("sqlite");
        Path file = dir.resolve("plugin data \u00e4\ud55c.db");
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + file)) {
            basics(c); types(c); transactions(c); functions(c); listeners(c); errors(c); meta(c); copies(c, dir);
        }
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + file); Statement t = c.createStatement()) {
            rows("again", t.executeQuery("select count(*), sum(points) from players"));
        }
        threads(file);
        try (Connection c = DriverManager.getConnection("jdbc:sqlite::memory:"); Statement t = c.createStatement()) {
            rows("memory", t.executeQuery("with recursive n(x) as (select 1 union all select x+1 from n where x<50) select count(*), sum(x), avg(x), max(x)/0 from n"));
        }
        err("missing", () -> DriverManager.getConnection("jdbc:sqlite:" + dir.resolve("no/such/folder.db")).close());
        try (var l = Files.list(dir)) { for (Path p : l.toList()) Files.delete(p); }
        Files.delete(dir);
    }

    static void basics(Connection c) throws SQLException {
        try (Statement t = c.createStatement()) {
            s("create", t.executeUpdate("create table players(id integer primary key autoincrement, name text not null unique collate nocase, points real default 1.5, skin blob)"));
            s("insert", t.executeUpdate("insert into players(name) values('Alice'),('B\u00f6b'),('\ud55c\uae00')"));
            try (ResultSet k = t.getGeneratedKeys()) { k.next(); s("key", k.getLong(1)); }
            rows("all", t.executeQuery("select * from players order by id"));
            s("update", t.executeUpdate("update players set points = points * 2 where id > 1"));
            rows("like", t.executeQuery("select name, points, length(name), upper(name) from players where name like 'a%'"));
        }
        try (PreparedStatement p = c.prepareStatement("insert into players(name, points, skin) values(?,?,?)")) {
            for (int i = 0; i < 500; i++) {
                p.setString(1, "player" + i); p.setDouble(2, i / 4.0); p.setBytes(3, new byte[] {(byte) i, 0, -1}); p.addBatch();
            }
            c.setAutoCommit(false);
            s("batch", Arrays.stream(p.executeBatch()).sum());
            c.commit(); c.setAutoCommit(true);
        }
        try (PreparedStatement p = c.prepareStatement("select count(*), sum(points), min(name), max(length(skin)), group_concat(name) from players where points between ? and ?")) {
            p.setInt(1, 10); p.setDouble(2, 12.25);
            rows("range", p.executeQuery());
            p.setNull(1, Types.INTEGER); p.setObject(2, 5L);
            rows("null", p.executeQuery());
        }
    }

    static void types(Connection c) throws SQLException {
        try (Statement t = c.createStatement()) {
            rows("types", t.executeQuery("select 1, 9223372036854775807, -2147483649, 1.0, 1e300, 9e999, 'x', '', x'', x'00ff', null, typeof(1.0), 0.1+0.2, 7/2, 7/2.0, 'a'||1, cast('12abc' as integer)"));
            rows("json", t.executeQuery("select json_extract('{\"a\":[1,2,{\"b\":\"c\"}]}', '$.a[2].b'), json_array(1,'2',null), json('{ \"x\" : 1 }')"));
            rows("dates", t.executeQuery("select date('2024-02-29','+1 year'), strftime('%Y-%j', '2024-12-31'), julianday('2000-01-01'), unixepoch('2024-01-01')"));
            rows("window", t.executeQuery("select id, sum(points) over (order by id rows 2 preceding), rank() over (order by points desc) from players where id < 7 order by id"));
        }
        try (PreparedStatement p = c.prepareStatement("select ?, ?, ?, ?, ?, ?, ?")) {
            p.setString(1, "q\0r"); p.setBoolean(2, true); p.setLong(3, Long.MIN_VALUE); p.setFloat(4, 1.1f); p.setString(5, null); p.setBytes(6, new byte[0]); p.setString(7, "\ud83d\ude00");
            try (ResultSet r = p.executeQuery()) {
                r.next();
                s("bind.text", r.getString(1).length()); s("bind.bool", r.getBoolean(2)); s("bind.long", r.getLong(3)); s("bind.float", r.getFloat(4)); s("bind.null", r.getString(5) + " " + r.wasNull());
                s("bind.empty", r.getBytes(6).length); s("bind.emoji", r.getString(7).codePointAt(0)); s("bind.int.of.text", r.getInt(7));
            }
        }
    }

    static void transactions(Connection c) throws SQLException {
        c.setAutoCommit(false);
        try (Statement t = c.createStatement()) {
            t.executeUpdate("delete from players where id > 3"); rows("inside", t.executeQuery("select count(*) from players")); c.rollback();
            rows("rolled", t.executeQuery("select count(*) from players"));
            Savepoint p = c.setSavepoint("here"); t.executeUpdate("delete from players"); c.rollback(p); c.commit();
            rows("savepoint", t.executeQuery("select count(*) from players"));
        }
        c.commit(); c.setAutoCommit(true);
    }

    static void functions(Connection c) throws SQLException {
        Function.create(c, "twice", new Function() { protected void xFunc() throws SQLException {
            switch (value_type(0)) { case 1 -> result(value_long(0) * 2); case 2 -> result(value_double(0) * 2); case 3 -> result(value_text(0) + value_text(0)); case 4 -> result(value_blob(0)); default -> result(); } } });
        Function.create(c, "bad", new Function() { protected void xFunc() throws SQLException { if (args() > 1) error("too many: " + args()); else throw new IllegalStateException("no " + value_text(0)); } });
        Function.create(c, "product", new Function.Aggregate() { private double p = 1;
            protected void xStep() throws SQLException { p *= value_double(0); } protected void xFinal() throws SQLException { result(p); } });
        Function.create(c, "moving", new Function.Window() { private int n;
            protected void xStep() throws SQLException { n += value_int(0); } protected void xInverse() throws SQLException { n -= value_int(0); }
            protected void xValue() throws SQLException { result(n); } protected void xFinal() throws SQLException { result(n); } });
        try (Statement t = c.createStatement()) {
            rows("twice", t.executeQuery("select twice(21), twice(1.25), twice('\ud55c'), twice(x'0102'), twice(null)"));
            err("bad1", () -> rows("bad", t.executeQuery("select bad('luck')")));
            err("bad2", () -> rows("bad", t.executeQuery("select bad(1,2,3)")));
            rows("product", t.executeQuery("select x % 2, product(x) from (select 1 x union select 2 union select 3 union select 4 union select 5) group by x % 2"));
            rows("moving", t.executeQuery("select x, moving(x) over (order by x rows between 1 preceding and 1 following) from (select 1 x union select 2 union select 3 union select 4)"));
            Collation.create(c, "BACKWARDS", new Collation() { protected int xCompare(String x, String y) { return new StringBuilder(x).reverse().toString().compareTo(new StringBuilder(y).reverse().toString()); } });
            rows("collation", t.executeQuery("select * from (select 'abz' n union select 'bca' union select 'zzb') order by n collate BACKWARDS"));
            Function.destroy(c, "twice"); err("destroyed", () -> t.executeQuery("select twice(1)").close());
            Collation.destroy(c, "BACKWARDS"); err("uncollated", () -> t.executeQuery("select 'a' n union select 'b' order by n collate BACKWARDS").close());
        }
    }

    static void listeners(Connection c) throws SQLException {
        SQLiteConnection q = (SQLiteConnection) c;
        List<String> l = new ArrayList<>();
        SQLiteUpdateListener u = (type, db, table, row) -> l.add(type + " " + db + "." + table + " " + row);
        SQLiteCommitListener m = new SQLiteCommitListener() { public void onCommit() { l.add("commit"); } public void onRollback() { l.add("rollback"); } };
        q.addUpdateListener(u); q.addCommitListener(m);
        try (Statement t = c.createStatement()) {
            t.executeUpdate("insert into players(name) values('Zed')"); t.executeUpdate("update players set points = 0 where name = 'zed'"); t.executeUpdate("delete from players where name = 'ZED'");
            c.setAutoCommit(false); t.executeUpdate("update players set points = 3 where id = 1"); c.rollback(); c.setAutoCommit(true);
            s("heard", l); q.removeUpdateListener(u); q.removeCommitListener(m); l.clear();
            t.executeUpdate("update players set points = 1.5 where id = 1"); s("silent", l);
            int[] n = {0};
            ProgressHandler.setHandler(c, 50, new ProgressHandler() { protected int progress() { return n[0]++ > 20 ? 1 : 0; } });
            err("progress", () -> rows("never", t.executeQuery("with recursive n(x) as (select 1 union all select x+1 from n where x<1000000) select count(*) from n")));
            ProgressHandler.clearHandler(c); s("progress.calls", n[0] > 20);
        }
    }

    static void errors(Connection c) throws SQLException {
        try (Statement t = c.createStatement()) {
            err("syntax", () -> t.execute("selec 1")); err("table", () -> t.executeQuery("select * from nobody")); err("unique", () -> t.executeUpdate("insert into players(name) values('ALICE')"));
            err("notnull", () -> t.executeUpdate("insert into players(points) values(1)")); err("column", () -> t.executeQuery("select id from players").getString("other"));
            err("parameter", () -> c.prepareStatement("select ?").setInt(2, 1));
        }
        PreparedStatement p = c.prepareStatement("select 1"); p.close(); err("closed", p::executeQuery);
        Connection d = DriverManager.getConnection("jdbc:sqlite::memory:"); d.close(); err("closed.connection", d::createStatement); s("isClosed", d.isClosed());
    }

    static void meta(Connection c) throws SQLException {
        DatabaseMetaData m = c.getMetaData();
        s("product.name", m.getDatabaseProductName());
        try (ResultSet r = m.getTables(null, null, "%", new String[] {"TABLE"})) { while (r.next()) s("meta.table", r.getString("TABLE_NAME")); }
        try (ResultSet r = m.getColumns(null, null, "players", "%")) { while (r.next()) s("meta.column", r.getString("COLUMN_NAME") + " " + r.getString("TYPE_NAME") + " " + r.getInt("NULLABLE") + " " + r.getString("COLUMN_DEF") + " " + r.getString("IS_AUTOINCREMENT")); }
        try (ResultSet r = m.getPrimaryKeys(null, null, "players")) { while (r.next()) s("meta.key", r.getString("COLUMN_NAME")); }
        try (Statement t = c.createStatement(); ResultSet r = t.executeQuery("select id, name as n, points, skin, 1+1 from players limit 1")) {
            ResultSetMetaData k = r.getMetaData();
            for (int i = 1; i <= k.getColumnCount(); i++) s("result.column", k.getColumnName(i) + " " + k.getColumnTypeName(i) + " " + k.getTableName(i) + " " + k.isNullable(i) + " " + k.isAutoIncrement(i) + " " + k.getColumnClassName(i));
        }
    }

    static void copies(Connection c, Path dir) throws SQLException, IOException {
        Path copy = dir.resolve("copy.db");
        try (Statement t = c.createStatement()) { s("backup", t.executeUpdate("backup to '" + copy + "'")); }
        try (Connection d = DriverManager.getConnection("jdbc:sqlite::memory:"); Statement t = d.createStatement()) {
            s("restore", t.executeUpdate("restore from '" + copy + "'")); rows("restored", t.executeQuery("select count(*), max(id) from players"));
            byte[] b = ((SQLiteConnection) d).serialize("main"); s("serialized", new String(b, 0, 15) + " " + b.length % 4096);
            try (Connection e = DriverManager.getConnection("jdbc:sqlite::memory:"); Statement k = e.createStatement()) { ((SQLiteConnection) e).deserialize("main", b); rows("deserialized", k.executeQuery("select count(*) from players")); }
        }
    }

    static void threads(Path file) throws Exception {
        SQLiteConfig f = new SQLiteConfig(); f.setJournalMode(SQLiteConfig.JournalMode.WAL); f.setBusyTimeout(10000); f.setSynchronous(SQLiteConfig.SynchronousMode.OFF);
        try (Connection c = f.createConnection("jdbc:sqlite:" + file); Statement t = c.createStatement()) { t.executeUpdate("create table hits(who int, n int)"); rows("mode", t.executeQuery("pragma journal_mode")); }
        List<Thread> l = new ArrayList<>(); List<String> bad = Collections.synchronizedList(new ArrayList<>());
        for (int i = 0; i < 4; i++) { int who = i; Thread t = new Thread(() -> {
            try (Connection c = f.createConnection("jdbc:sqlite:" + file); PreparedStatement p = c.prepareStatement("insert into hits values(?,?)")) { for (int k = 0; k < 50; k++) { p.setInt(1, who); p.setInt(2, k); p.executeUpdate(); } }
            catch (Exception e) { bad.add(e.toString()); } }); l.add(t); t.start(); }
        for (Thread t : l) t.join();
        try (Connection c = f.createConnection("jdbc:sqlite:" + file); Statement t = c.createStatement()) { s("bad", bad); rows("hits", t.executeQuery("select who, count(*), sum(n) from hits group by who order by who")); t.executeUpdate("drop table hits"); }
    }
}
