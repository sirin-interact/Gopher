import java.io.StringReader;
import java.io.StringWriter;
import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import javax.xml.namespace.NamespaceContext;
import javax.xml.parsers.DocumentBuilder;
import javax.xml.parsers.DocumentBuilderFactory;
import javax.xml.parsers.SAXParser;
import javax.xml.parsers.SAXParserFactory;
import javax.xml.stream.XMLEventReader;
import javax.xml.stream.XMLInputFactory;
import javax.xml.stream.XMLOutputFactory;
import javax.xml.stream.XMLStreamConstants;
import javax.xml.stream.XMLStreamWriter;
import javax.xml.transform.OutputKeys;
import javax.xml.transform.Transformer;
import javax.xml.transform.TransformerFactory;
import javax.xml.transform.dom.DOMSource;
import javax.xml.transform.stream.StreamResult;
import javax.xml.xpath.XPath;
import javax.xml.xpath.XPathConstants;
import javax.xml.xpath.XPathExpression;
import javax.xml.xpath.XPathFactory;
import org.w3c.dom.Attr;
import org.w3c.dom.Document;
import org.w3c.dom.Element;
import org.w3c.dom.Node;
import org.w3c.dom.NodeList;
import org.xml.sax.Attributes;
import org.xml.sax.InputSource;
import org.xml.sax.helpers.DefaultHandler;

/** DOM, SAX, XPath, Transformer and StAX over one fixed document. */
public class LibXml {
    static final String DOC = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
            + "<!DOCTYPE shop [\n"
            + "  <!ENTITY greeting \"hello &lt;b&gt;\">\n"
            + "  <!ENTITY nbsp \"&#160;\">\n"
            + "]>\n"
            + "<shop xmlns=\"http://example.test/shop\" xmlns:s=\"http://example.test/stock\">\n"
            + "  <name>&greeting; &nbsp; shop</name>\n"
            + "  <book id=\"b1\" s:stock=\"3\">\n"
            + "    <title>First</title>\n"
            + "    <price currency=\"EUR\">12.50</price>\n"
            + "  </book>\n"
            + "\n"
            + "  <book id=\"b2\" s:stock=\"0\">\n"
            + "    <title>Second &amp; last</title>\n"
            + "    <price currency=\"USD\">99</price>\n"
            + "  </book>\n"
            + "</shop>\n";

    static final String BROKEN = "<a>\n  <b>\n    <c>text</c>\n</a>\n";

    public static void main(String[] args) throws Exception {
        dom();
        sax();
        xpath();
        transform();
        stax();
        errors();
    }

    static void line(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static Document parseDom(String xml) throws Exception {
        DocumentBuilderFactory factory = DocumentBuilderFactory.newInstance();
        factory.setNamespaceAware(true);
        DocumentBuilder builder = factory.newDocumentBuilder();
        return builder.parse(new InputSource(new StringReader(xml)));
    }

    static void dom() throws Exception {
        Document doc = parseDom(DOC);
        Element root = doc.getDocumentElement();
        line("dom.root", root.getNodeName() + " " + root.getLocalName() + " " + root.getNamespaceURI()
                + " " + root.getPrefix() + " " + root.getElementsByTagName("*").getLength());
        line("dom.child-count", root.getChildNodes().getLength());
        line("dom.first-child", root.getFirstChild().getNodeName());
        NodeList names = doc.getElementsByTagName("name");
        line("dom.name.length", names.getLength());
        line("dom.name.text", names.item(0).getTextContent());
        line("dom.name.nodeValue", names.item(0).getTextContent().length() + " " + (names.item(0).getNodeValue() == null));
        NodeList books = doc.getElementsByTagNameNS("http://example.test/shop", "book");
        line("dom.books", books.getLength());
        for (int i = 0; i < books.getLength(); i++) {
            Element book = (Element) books.item(i);
            line("dom.book." + i + ".id", book.getAttribute("id"));
            line("dom.book." + i + ".stock", book.getAttributeNS("http://example.test/stock", "stock"));
            line("dom.book." + i + ".attribute-count", book.getAttributes().getLength());
            Map<String, String> sorted = new TreeMap<>();
            org.w3c.dom.NamedNodeMap attributes = book.getAttributes();
            for (int a = 0; a < attributes.getLength(); a++) {
                Attr attr = (Attr) attributes.item(a);
                sorted.put(attr.getName(), attr.getValue());
            }
            for (Map.Entry<String, String> e : sorted.entrySet()) line("dom.book." + i + "." + e.getKey(), e.getValue());
        }
        line("dom.missing", doc.getElementsByTagName("nope").getLength() + " " + (root.getElementsByTagNameNS("*", "nope").item(0) == null));
        line("dom.text-of-missing", root.getElementsByTagName("nope").item(0) == null);
        Node first = books.item(0);
        line("dom.types", first.getNodeType() + " " + first.getParentNode().getNodeName()
                + " " + (first.getPreviousSibling() == null ? "none" : "sibling"));
        line("dom.ownerDocument", first.getOwnerDocument() == doc);
        line("dom.text-node", books.item(0).getChildNodes().item(1).getNodeType() + " "
                + books.item(0).getChildNodes().item(1).getNodeName());
        Element made = doc.createElementNS("http://example.test/shop", "tag");
        made.setAttribute("k", "v");
        made.setTextContent("value");
        line("dom.created", made.getNodeName() + " " + made.getAttribute("k") + " " + made.getTextContent());
        line("dom.append", root.appendChild(made).getNodeName() + " " + root.getLastChild().getNodeName());
    }

    static void sax() throws Exception {
        SAXParserFactory factory = SAXParserFactory.newInstance();
        factory.setNamespaceAware(true);
        SAXParser parser = factory.newSAXParser();
        LibXmlEvents events = new LibXmlEvents();
        parser.parse(new InputSource(new StringReader(DOC)), events);
        line("sax.events", events.events.size());
        for (int i = 0; i < events.events.size(); i++) line("sax.event." + i, events.events.get(i));
        line("sax.greeting", events.text);
        line("sax.entity", events.entity);
    }

    static void xpath() throws Exception {
        Document doc = parseDom(DOC);
        XPathFactory xpathFactory = XPathFactory.newInstance();
        XPath xpath = xpathFactory.newXPath();
        xpath.setNamespaceContext(new LibXmlNamespaces());
        String[] expressions = {
            "string(//p:name)",
            "count(//p:book)",
            "count(//s:book)",
            "//p:book[2]/p:title",
            "//p:book[position()=1]/p:price/text()",
            "//p:book/@id",
            "boolean(//p:book[@id='b2'])",
            "boolean(//p:book[@id='b9'])",
            "string-length(//p:title)",
            "number(//p:price[2])",
            "//p:price[@currency='EUR']/text()",
            "count(//* | //text())",
            "name(//p:shop)",
            "local-name(//p:shop/p:name)",
            "namespace-uri(//p:shop)",
            "count(//s:stock)"
        };
        for (String expression : expressions) {
            line("xpath." + expression.length() + "." + expression.substring(0, Math.min(12, expression.length())),
                    xpath.evaluate(expression, doc));
        }
        XPathExpression compiled = xpath.compile("//p:book/p:title");
        NodeList nodes = (NodeList) compiled.evaluate(doc, XPathConstants.NODESET);
        line("xpath.node-set", nodes.getLength());
        for (int i = 0; i < nodes.getLength(); i++) line("xpath.node." + i, nodes.item(i).getTextContent());
        NodeList ids = (NodeList) xpath.evaluate("//p:book/@id", doc, XPathConstants.NODESET);
        for (int i = 0; i < ids.getLength(); i++) line("xpath.id." + i, ids.item(i).getNodeValue());
        Node anyBook = (Node) xpath.evaluate("//p:book", doc, XPathConstants.NODE);
        line("xpath.nodeset-type", anyBook == null ? -1 : anyBook.getNodeType());
        line("xpath.boolean", xpath.evaluate("//p:book", doc, XPathConstants.BOOLEAN));
        line("xpath.number", xpath.evaluate("count(//p:book)", doc, XPathConstants.NUMBER));
        try {
            xpath.compile("///");
            line("xpath.broken", "none");
        } catch (Exception e) {
            line("xpath.broken", e.getClass().getName() + " " + e.getMessage());
        }
    }

    static void transform() throws Exception {
        Document doc = parseDom(DOC);
        TransformerFactory factory = TransformerFactory.newInstance();
        Transformer transformer = factory.newTransformer();
        transformer.setOutputProperty(OutputKeys.INDENT, "no");
        transformer.setOutputProperty(OutputKeys.ENCODING, "UTF-8");
        line("transform.indent", transformer.getOutputProperty(OutputKeys.INDENT));
        line("transform.encoding", transformer.getOutputProperty(OutputKeys.ENCODING));
        StringWriter out = new StringWriter();
        transformer.transform(new DOMSource(doc), new StreamResult(out));
        String xml = out.toString();
        line("transform.length", xml.length());
        line("transform.declaration", xml.startsWith("<?xml"));
        line("transform.newlines", count(xml, '\n'));
        line("transform.contains-entity", xml.contains("&nbsp;") || xml.contains(" "));

        Document empty = parseDom("<r><e/></r>");
        StringWriter plain = new StringWriter();
        transformer.transform(new DOMSource(empty), new StreamResult(plain));
        line("transform.empty", plain.toString());

        StringWriter method = new StringWriter();
        transformer.setOutputProperty(OutputKeys.METHOD, "xml");
        transformer.setOutputProperty(OutputKeys.OMIT_XML_DECLARATION, "yes");
        transformer.transform(new DOMSource(empty), new StreamResult(method));
        line("transform.omitted", method.toString());
    }

    static int count(String s, char c) {
        int n = 0;
        for (int i = 0; i < s.length(); i++) if (s.charAt(i) == c) n++;
        return n;
    }

    static void stax() throws Exception {
        XMLInputFactory in = XMLInputFactory.newInstance();
        XMLEventReader reader = in.createXMLEventReader(new StringReader(DOC));
        int events = 0;
        List<String> seen = new ArrayList<>();
        while (reader.hasNext()) {
            int type = reader.nextEvent().getEventType();
            events++;
            seen.add(Integer.toString(type));
        }
        reader.close();
        line("stax.events", events);
        line("stax.types", String.join(",", seen.subList(0, Math.min(12, seen.size()))));

        StringWriter buffer = new StringWriter();
        XMLStreamWriter writer = XMLOutputFactory.newInstance().createXMLStreamWriter(buffer);
        writer.writeStartDocument("UTF-8", "1.0");
        writer.writeStartElement("root");
        writer.writeDefaultNamespace("http://example.test/out");
        writer.writeNamespace("s", "http://example.test/stock");
        writer.writeAttribute("id", "a1");
        writer.writeAttribute("s:kind", "test");
        writer.writeStartElement("child");
        writer.writeCharacters("text & <more>");
        writer.writeEndElement();
        writer.writeEmptyElement("empty");
        writer.writeEndElement();
        writer.writeEndDocument();
        writer.flush();
        String written = buffer.toString();
        line("stax.written.length", written.length());
        line("stax.written", written);

        XMLEventReader back = in.createXMLEventReader(new StringReader(written));
        int names = 0;
        while (back.hasNext()) {
            if (back.nextEvent().getEventType() == XMLStreamConstants.START_ELEMENT) names++;
        }
        back.close();
        line("stax.reread", names);
    }

    static void errors() {
        try {
            parseDom(BROKEN);
            line("error.dom", "none");
        } catch (Exception e) {
            line("error.dom", e.getClass().getName() + " " + first(e.getMessage()));
        }
        SAXParserFactory factory = SAXParserFactory.newInstance();
        factory.setNamespaceAware(true);
        try {
            factory.newSAXParser().parse(new InputSource(new StringReader(BROKEN)), new LibXmlEvents());
            line("error.sax", "none");
        } catch (org.xml.sax.SAXParseException e) {
            line("error.sax", e.getClass().getName() + " " + first(e.getMessage())
                    + " line " + e.getLineNumber() + " col " + e.getColumnNumber());
        } catch (Exception e) {
            line("error.sax", e.getClass().getName() + " " + first(e.getMessage()));
        }
        try {
            factory.newSAXParser().parse(new InputSource(new StringReader("<a>&unknown;</a>")), new LibXmlEvents());
            line("error.entity", "none");
        } catch (org.xml.sax.SAXParseException e) {
            line("error.entity", e.getClass().getName() + " " + first(e.getMessage()) + " line " + e.getLineNumber());
        } catch (Exception e) {
            line("error.entity", e.getClass().getName() + " " + first(e.getMessage()));
        }
        try {
            parseDom("<a xmlns:x='u'><b/></a>");
            line("error.good", "none");
        } catch (Exception e) {
            line("error.good", e.getClass().getName() + " " + first(e.getMessage()));
        }
        try {
            DocumentBuilderFactory.newInstance().newDocumentBuilder().parse((InputSource) null);
            line("error.null", "none");
        } catch (Exception e) {
            line("error.null", e.getClass().getName() + " " + first(e.getMessage()));
        }
    }

    static String first(String message) {
        if (message == null) return "null";
        int stop = message.indexOf('\n');
        return stop < 0 ? message : message.substring(0, stop);
    }

    static final class LibXmlNamespaces implements NamespaceContext {
        public String getNamespaceURI(String prefix) {
            if ("s".equals(prefix)) return "http://example.test/stock";
            if ("p".equals(prefix)) return "http://example.test/shop";
            return "";
        }

        public String getPrefix(String uri) {
            if ("http://example.test/stock".equals(uri)) return "s";
            if ("http://example.test/shop".equals(uri)) return "p";
            return null;
        }

        public Iterator<String> getPrefixes(String uri) {
            List<String> prefixes = new ArrayList<>();
            if ("http://example.test/stock".equals(uri)) prefixes.add("s");
            if ("http://example.test/shop".equals(uri)) prefixes.add("p");
            return prefixes.iterator();
        }
    }

    static final class LibXmlEvents extends DefaultHandler {
        final List<String> events = new ArrayList<>();
        String text = "";
        String entity = "";
        org.xml.sax.Locator locator;

        public void startElement(String uri, String local, String qname, Attributes attributes) {
            events.add("start " + qname + " " + uri + " " + local + " " + attributes.getLength()
                    + " line " + (locator == null ? -1 : locator.getLineNumber())
                    + " col " + (locator == null ? -1 : locator.getColumnNumber()));
        }

        public void endElement(String uri, String local, String qname) {
            events.add("end " + qname + " line " + (locator == null ? -1 : locator.getLineNumber()));
        }

        public void characters(char[] ch, int start, int length) {
            String value = new String(ch, start, length).trim();
            if (!value.isEmpty() && value.length() > text.length()) text = value;
        }

        public void entityRef(String name) {
            events.add("entity " + name);
        }

        public void skippedEntity(String name) {
            events.add("skipped " + name);
        }

        public void setDocumentLocator(org.xml.sax.Locator locator) {
            this.locator = locator;
        }
    }
}