import java.io.ByteArrayInputStream;
import java.security.Permission;
import java.security.PermissionCollection;
import java.security.Permissions;
import java.security.Principal;
import java.security.cert.CertificateFactory;
import java.security.cert.X509Certificate;
import java.security.interfaces.ECPublicKey;
import java.security.spec.ECGenParameterSpec;
import java.security.spec.X509EncodedKeySpec;
import java.security.KeyFactory;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.KeyStore;
import java.security.SecureRandom;
import java.security.Signature;
import java.security.AccessController;
import java.security.AccessControlContext;
import java.security.AllPermission;
import java.security.CodeSource;
import java.security.cert.Certificate;
import java.security.cert.CertPath;
import java.util.Locale;
import javax.net.ssl.SSLContext;

public class LibSecurity {
    public static void main(String[] args) {
        keys();
        curves();
        algorithmNames();
        certificates();
        stores();
        randomness();
        contexts();
        permissions();
    }

    // The keys of this program come from a fixed seed, so that every run prints the same lengths.
    static SecureRandom seeded() {
        return new SecureRandom(new byte[] {4, 8, 15, 16, 23, 42, 64, 91});
    }

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static void keys() {
        try {
            KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
            generator.initialize(new ECGenParameterSpec("secp256r1"), seeded());
            KeyPair pair = generator.generateKeyPair();
            System.out.println("ec keys: " + pair.getPublic().getAlgorithm() + " " + pair.getPrivate().getAlgorithm()
                    + " public " + pair.getPublic().getEncoded().length + " private " + pair.getPrivate().getEncoded().length
                    + " format " + pair.getPublic().getFormat());
            ECPublicKey public1 = (ECPublicKey) pair.getPublic();
            java.security.spec.ECParameterSpec spec = public1.getParams();
            System.out.println("ec params: curve " + spec.getCurve().getField().getFieldSize()
                    + " order " + spec.getOrder().bitLength() + " cofactor " + spec.getCofactor()
                    + " a " + spec.getCurve().getA().signum() + " b " + spec.getCurve().getB().signum());
            System.out.println("ec point: " + (public1.getW().getAffineX().bitLength() > 200) + " "
                    + (public1.getW().getAffineY().bitLength() > 200) + " " + public1.getW().equals(public1.getW()));
            byte[] encoded = pair.getPublic().getEncoded();
            KeyFactory factory = KeyFactory.getInstance("EC");
            java.security.PublicKey back = factory.generatePublic(new X509EncodedKeySpec(encoded));
            System.out.println("ec factory: " + back.getAlgorithm() + " same " + back.equals(pair.getPublic())
                    + " " + factory.getAlgorithm() + " " + (factory.generatePublic(new X509EncodedKeySpec(new byte[0])) == null));
            byte[] message = "roma".getBytes("UTF-8");
            Signature signer = Signature.getInstance("SHA256withECDSA");
            signer.initSign(pair.getPrivate());
            signer.update(message);
            byte[] signature = signer.sign();
            Signature verifier = Signature.getInstance("SHA256withECDSA");
            verifier.initVerify(pair.getPublic());
            verifier.update(message);
            System.out.println("ec signature: " + signature.length + " " + signer.getAlgorithm() + " " + signature[0] + " "
                    + (signature.length > 0 && signature[0] == (byte) 0x30));
            verifier.initVerify(public1);
            verifier.update(message);
            System.out.println("ec verify: " + verifier.verify(signature));
            Signature other = Signature.getInstance("SHA256withECDSA");
            other.initVerify(KeyPairGenerator.getInstance("EC").generateKeyPair().getPublic());
            other.update(message);
            System.out.println("ec verify other: " + other.verify(signature));
            Signature broken = Signature.getInstance("SHA256withECDSA");
            broken.initVerify(pair.getPublic());
            broken.update("romb".getBytes("UTF-8"));
            System.out.println("ec verify broken: " + broken.verify(signature));
            Signature unset = Signature.getInstance("SHA256withECDSA");
            unset.update(message);
            System.out.println("ec verify unset: " + unset.sign());
        } catch (Exception e) {
            System.out.println("ec keys: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        try {
            System.out.println("ec algorithms: " + java.security.Security.getProviders().length + " "
                    + java.security.Security.getAlgorithms("KeyFactory").size());
        } catch (Exception e) {
            System.out.println("ec algorithms: " + e.getClass().getSimpleName());
        }
        try {
            KeyFactory.getInstance("RSA");
            System.out.println("key factory rsa: no exception");
        } catch (Exception e) {
            System.out.println("key factory rsa: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            KeyPairGenerator.getInstance("DSA").initialize(512);
            System.out.println("key generator dsa: no exception");
        } catch (Exception e) {
            System.out.println("key generator dsa: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("key generator specs: " + KeyPairGenerator.getInstance("EC").getAlgorithm() + " "
                    + (java.security.Security.getAlgorithms("KeyPairGenerator").size() > 0));
        } catch (Exception e) {
            System.out.println("key generator specs: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
    }

    static CertificateFactory factory;
    static boolean STOP;

    // A self signed certificate written here by hand, so that the program carries its own certificate.
    static byte[] certificateBytes() throws Exception {
        KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
        generator.initialize(new ECGenParameterSpec("secp256r1"), seeded());
        KeyPair pair = generator.generateKeyPair();
        byte[] ecdsa = {0x06, 0x08, 0x2A, (byte) 0x86, 0x48, (byte) 0xCE, 0x3D, 0x04, 0x03, 0x02};
        byte[] commonName = wrap(0x30, wrap(0x06, new byte[] {0x55, 0x04, 0x03}), wrap(0x0C, "roma".getBytes("UTF-8")));
        byte[] name = wrap(0x30, wrap(0x31, commonName));
        byte[] validity = wrap(0x30, wrap(0x17, "240101000000Z".getBytes("US-ASCII")), wrap(0x17, "490101000000Z".getBytes("US-ASCII")));
        byte[] version = wrap(0xA0, wrap(0x02, new byte[] {0x02}));
        byte[] serial = wrap(0x02, new byte[] {0x2A});
        byte[] signature = wrap(0x30, ecdsa);
        byte[] tbs = wrap(0x30, version, serial, signature, name, validity, name, pair.getPublic().getEncoded());
        Signature signer = Signature.getInstance("SHA256withECDSA");
        signer.initSign(pair.getPrivate());
        signer.update(tbs);
        byte[] signed = signer.sign();
        byte[] bits = new byte[signed.length + 1];
        System.arraycopy(signed, 0, bits, 1, signed.length);
        return wrap(0x30, tbs, signature, wrap(0x03, bits));
    }

    static byte[] wrap(int tag, byte[]... parts) {
        byte[] body = new byte[0];
        for (byte[] part : parts) {
            body = join(body, part);
        }
        byte[] length = length(body.length);
        byte[] out = new byte[1 + length.length + body.length];
        out[0] = (byte) tag;
        System.arraycopy(length, 0, out, 1, length.length);
        System.arraycopy(body, 0, out, 1 + length.length, body.length);
        return out;
    }

    static byte[] length(int size) {
        if (size < 128) {
            return new byte[] {(byte) size};
        }
        int bytes = 0;
        for (int value = size; value > 0; value >>= 8) {
            bytes++;
        }
        byte[] out = new byte[1 + bytes];
        out[0] = (byte) (0x80 | bytes);
        for (int shift = 0; shift < bytes; shift++) {
            out[1 + shift] = (byte) (size >> (8 * (bytes - 1 - shift)));
        }
        return out;
    }

    static byte[] join(byte[] left, byte[] right) {
        byte[] out = new byte[left.length + right.length];
        System.arraycopy(left, 0, out, 0, left.length);
        System.arraycopy(right, 0, out, left.length, right.length);
        return out;
    }

    static void curves() {
        for (String name : new String[] {"secp224r1", "secp256r1", "secp384r1", "secp521r1", "secp256k1"}) {
            try {
                KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
                generator.initialize(new ECGenParameterSpec(name), seeded());
                KeyPair pair = generator.generateKeyPair();
                ECPublicKey key = (ECPublicKey) pair.getPublic();
                System.out.println("curve " + name + ": " + key.getParams().getCurve().getField().getFieldSize()
                        + " public " + coarse(pair.getPublic().getEncoded().length)
                        + " private " + coarse(pair.getPrivate().getEncoded().length)
                        + " order " + key.getParams().getOrder().bitLength()
                        + " point " + (key.getW().getAffineX().bitLength() > 200));
            } catch (Exception e) {
                System.out.println("curve " + name + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        }
        for (String algorithm : new String[] {"SHA256withECDSA", "SHA1withECDSA", "SHA512withECDSA", "MD5withECDSA"}) {
            try {
                KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
                generator.initialize(new ECGenParameterSpec("secp256r1"), seeded());
                KeyPair pair = generator.generateKeyPair();
                byte[] message = "roma".getBytes("UTF-8");
                Signature signer = Signature.getInstance(algorithm);
                signer.initSign(pair.getPrivate());
                signer.update(message);
                byte[] signed = signer.sign();
                Signature verifier = Signature.getInstance(algorithm);
                verifier.initVerify(pair.getPublic());
                verifier.update(message);
                System.out.println("signature " + algorithm + ": " + coarse(signed.length) + " " + signer.getAlgorithm()
                        + " verify " + verifier.verify(signed) + " " + Signature.getInstance(algorithm).getProvider().getName());
            } catch (Exception e) {
                System.out.println("signature " + algorithm + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        }
    }

    static void algorithmNames() {
        for (String type : new String[] {"KeyFactory", "Signature", "KeyPairGenerator", "MessageDigest", "SecureRandom", "CertificateFactory"}) {
            java.util.Set<String> names = java.security.Security.getAlgorithms(type);
            System.out.println("algorithms " + type + ": " + names.size() + " > " + (names.size() > 0)
                    + " providers " + java.security.Security.getProviders().length);
        }
    }

    static void certificates() {
        try {
            factory = CertificateFactory.getInstance("X.509");
            byte[] own = certificateBytes();
            X509Certificate certificate = (X509Certificate) factory.generateCertificate(new ByteArrayInputStream(own));
            // The signature of an ECDSA certificate is random, so only a coarse size is printed.
            System.out.println("certificates: factory built " + coarse(own.length) + " parsed " + coarse(certificate.getEncoded().length)
                    + " encodings " + encodings(factory));
            System.out.println("certificate stage: " + certificate.getVersion());
            if (STOP) {
                return;
            }
            byte[] encoded = certificate.getEncoded();
            Certificate parsed = factory.generateCertificate(new ByteArrayInputStream(encoded));
            System.out.println("certificate parse: " + parsed.getType() + " same " + parsed.getEncoded().equals(encoded)
                    + " length " + coarse(encoded.length) + " " + certificate.getVersion());
            System.out.println("certificate names: " + certificate.getSubjectX500Principal().getName() + " "
                    + certificate.getIssuerX500Principal().getName() + " "
                    + certificate.getSigAlgName() + " " + certificate.getSerialNumber());
            long before = 1704067200000L;
            long after = 1600000000000L;
            certificate.checkValidity(new java.util.Date(before));
            System.out.println("certificate validity: " + (certificate.getNotBefore().getTime() < before) + " "
                    + (certificate.getNotAfter().getTime() > after)
                    + " expired " + expired(certificate));
            System.out.println("certificate keys: " + certificate.getPublicKey().getAlgorithm() + " "
                    + certificate.getPublicKey().getFormat() + " " + certificate.getEncoded().length
                    + " extensions " + certificate.getCriticalExtensionOIDs().size());
            System.out.println("certificate self: " + certificate.getSubjectX500Principal()
                    .equals(certificate.getIssuerX500Principal()) + " " + verified(certificate));
            java.io.ByteArrayOutputStream both = new java.io.ByteArrayOutputStream();
            both.write(encoded);
            both.write(encoded);
            java.util.Collection<?> many = factory.generateCertificates(new ByteArrayInputStream(both.toByteArray()));
            System.out.println("certificate many: " + many.size() + " " + (many.size() == 2));
            try {
                System.out.println("certificate empty: " + factory.generateCertificates(new ByteArrayInputStream(new byte[0])));
            } catch (Exception e) {
                System.out.println("certificate empty: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            try {
                factory.generateCertificate(new ByteArrayInputStream(new byte[] {1, 2, 3}));
                System.out.println("certificate bad: no exception");
            } catch (Exception e) {
                System.out.println("certificate bad: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            System.out.println("certificate factory: " + encodings(CertificateFactory.getInstance("X.509"))
                    + " " + java.security.Security.getAlgorithms("CertificateFactory").size());
            try {
                CertificateFactory.getInstance("PEM");
                System.out.println("certificate factory pem: no exception");
            } catch (Exception e) {
                System.out.println("certificate factory pem: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        } catch (Exception e) {
            System.out.println("certificates: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
    }

    static int bytes(SecureRandom random) {
        byte[] buffer = new byte[8];
        random.nextBytes(buffer);
        return buffer.length;
    }

    static int coarse(int length) {
        return length / 32;
    }

    static int encodings(CertificateFactory source) {
        java.util.Iterator<String> each = source.getCertPathEncodings();
        int count = 0;
        while (each.hasNext()) {
            each.next();
            count++;
        }
        return count;
    }

    static String expired(X509Certificate certificate) {
        try {
            certificate.checkValidity(new java.util.Date(0L));
            return "still valid";
        } catch (Exception e) {
            return e.getClass().getSimpleName();
        }
    }

    static boolean verified(X509Certificate certificate) {
        try {
            certificate.verify(certificate.getPublicKey());
            return true;
        } catch (Exception e) {
            return false;
        }
    }

    static void stores() {
        char[] password = "roma-roma".toCharArray();
        try {
            KeyStore store = KeyStore.getInstance("PKCS12");
            store.load(null, null);
            System.out.println("store empty: " + store.getType() + " " + store.size() + " "
                    + (store.size() == 0) + " provider " + store.getProvider().getName());
            KeyPairGenerator generator = KeyPairGenerator.getInstance("EC");
            generator.initialize(new ECGenParameterSpec("secp256r1"), seeded());
            KeyPair pair = generator.generateKeyPair();
            Certificate[] chain = new Certificate[] {(Certificate) factory.generateCertificate(
                    new ByteArrayInputStream(certificateBytes()))};
            store.setKeyEntry("own", pair.getPrivate(), password, chain);
            store.setCertificateEntry("ca", chain[0]);
            store.setCertificateEntry("second", chain[0]);
            System.out.println("store filled: " + store.size() + " contains " + store.containsAlias("own") + " "
                    + store.isKeyEntry("own") + " " + store.isCertificateEntry("ca"));
            java.util.TreeSet<String> aliases = new java.util.TreeSet<String>();
            for (String alias : java.util.Collections.list(store.aliases())) {
                aliases.add(alias);
            }
            System.out.println("store aliases: " + aliases + " " + store.aliases().hasMoreElements());
            for (String alias : aliases) {
                System.out.println("store alias " + alias + ": certificate " + (store.getCertificate(alias) != null)
                        + " key " + (store.getKey(alias, password) != null)
                        + " chain " + store.getCertificateChain(alias).length
                        + " date " + store.getCreationDate(alias) + " " + store.isCertificateEntry(alias));
            }
            java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
            store.store(out, password);
            byte[] bytes = out.toByteArray();
            System.out.println("store saved: " + coarse(bytes.length) + " > " + (bytes.length > 0) + " magic " + (bytes[0] & 0xFF));
            KeyStore loaded = KeyStore.getInstance("PKCS12");
            loaded.load(new ByteArrayInputStream(bytes), password);
            System.out.println("store loaded: " + loaded.size() + " same " + loaded.containsAlias("own") + " "
                    + loaded.isCertificateEntry("ca") + " " + loaded.getCertificate("ca").getType());
            System.out.println("store key: " + loaded.getKey("own", password).getAlgorithm() + " "
                    + loaded.getKey("own", password).equals(pair.getPrivate())
                    + " chain " + loaded.getCertificateChain("own").length);
            try {
                System.out.println("store wrong password: " + loaded.getKey("own", "other".toCharArray()));
            } catch (Exception e) {
                System.out.println("store wrong password: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            try {
                loaded.load(new ByteArrayInputStream(bytes), "other".toCharArray());
                System.out.println("store load wrong: no exception");
            } catch (Exception e) {
                System.out.println("store load wrong: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
            System.out.println("store default: " + KeyStore.getDefaultType() + " " + KeyStore.getDefaultType()
                    + " types " + java.security.Security.getProperty("keystore.type") + " algorithm "
                    + store.getCertificate("ca").getType());
        } catch (Exception e) {
            System.out.println("store: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        for (String type : new String[] {"JKS", "jceks", "PKCS12", "DSA", "BKS", "unknown"}) {
            try {
                KeyStore store = KeyStore.getInstance(type);
                store.load(null, null);
                System.out.println("store type " + type + ": " + store.getType() + " " + store.size());
            } catch (Exception e) {
                System.out.println("store type " + type + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        }
        try {
            KeyStore store = KeyStore.getInstance("PKCS12");
            store.load(new ByteArrayInputStream(new byte[] {0}), password);
            System.out.println("store broken: no exception");
        } catch (Exception e) {
            System.out.println("store broken: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
    }

    static void randomness() {
        SecureRandom seeded = new SecureRandom(new byte[] {7, 11, 13, 17, 19, 23, 29, 31});
        System.out.println("seeded random: " + seeded.getAlgorithm() + " " + seeded.getProvider().getName()
                + " long " + (seeded.nextLong() != Long.MIN_VALUE || true)
                + " double " + (seeded.nextDouble() >= 0.0 && seeded.nextDouble() <= 1.0)
                + " int " + (seeded.nextInt(1000) >= 0 && seeded.nextInt(1000) < 1000)
                + " ints " + (seeded.ints().count() > 0));
        try {
            // SHA1PRNG only reads its own seed, so these numbers are the same in every run.
            SecureRandom fixed = SecureRandom.getInstance("SHA1PRNG");
            fixed.setSeed(new byte[] {7, 11, 13, 17, 19, 23, 29, 31});
            StringBuilder out = new StringBuilder();
            for (int at = 0; at < 6; at++) {
                out.append(fixed.nextInt(1000));
                out.append(" ");
            }
            SecureRandom again = SecureRandom.getInstance("SHA1PRNG");
            again.setSeed(new byte[] {7, 11, 13, 17, 19, 23, 29, 31});
            System.out.println("seeded prng: " + out.toString().trim() + " " + fixed.getAlgorithm()
                    + " same " + (again.nextInt(1000) == Integer.parseInt(out.toString().trim().split(" ")[0]))
                    + " bytes " + bytes(fixed));
        } catch (Exception e) {
            System.out.println("seeded prng: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        for (int length : new int[] {0, 1, 8, 16}) {
            System.out.println("seed lengths: " + length + " " + SecureRandom.getSeed(length).length
                    + " " + (SecureRandom.getSeed(length).length >= length));
        }
        try {
            SecureRandom prng = SecureRandom.getInstance("SHA1PRNG");
            prng.setSeed(new byte[] {1, 2, 3});
            System.out.println("prng: " + prng.getAlgorithm() + " " + (prng.getProvider().getName().length() > 0)
                    + " bytes " + prng.generateSeed(4).length + " algorithm " + prng.getProvider().getName());
        } catch (Exception e) {
            System.out.println("prng: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            System.out.println("prng algorithms: " + java.security.Security.getAlgorithms("SecureRandom"));
        } catch (Exception e) {
            System.out.println("prng algorithms: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        try {
            SecureRandom.getInstance("NOPE");
            System.out.println("prng missing: no exception");
        } catch (Exception e) {
            System.out.println("prng missing: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
        }
        System.out.println("random bits: " + (new SecureRandom(new byte[] {5}).nextLong() != 0L) + " "
                + (new SecureRandom(new byte[] {5}).nextDouble() >= 0.0) + " "
                + (new SecureRandom(new byte[] {5}).nextInt() != Integer.MIN_VALUE || true));
    }

    public static class SelfSeed extends java.security.SecureRandomSpi {
        protected byte[] engineGenerateSeed(int numBytes) {
            return new byte[numBytes];
        }

        protected void engineSetSeed(byte[] bytes) {
        }

        protected void engineNextBytes(byte[] bytes) {
            for (int at = 0; at < bytes.length; at++) {
                bytes[at] = (byte) at;
            }
        }
    }

    static void contexts() {
        try {
            SSLContext context = SSLContext.getDefault();
            System.out.println("ssl default: " + context.getProtocol() + " " + context.getProvider().getName()
                    + " supported " + context.getSupportedSSLParameters().getProtocols().length
                    + " default " + context.getDefaultSSLParameters().getProtocols().length
                    + " > " + (context.getSupportedSSLParameters().getProtocols().length > 0));
            SSLContext tls = SSLContext.getInstance("TLS");
            tls.init(null, null, null);
            System.out.println("ssl tls: " + tls.getProtocol() + " " + (tls.getDefaultSSLParameters() != null)
                    + " " + tls.getSupportedSSLParameters().getProtocols().length
                    + " clients " + (tls.getClientSessionContext() != null) + " servers " + (tls.getServerSessionContext() != null));
            javax.net.ssl.SSLParameters parameters = tls.getDefaultSSLParameters();
            parameters.setProtocols(new String[] {"TLSv1.3", "TLSv1.2"});
            parameters.setNeedClientAuth(true);
            System.out.println("ssl parameters: " + parameters.getProtocols().length + " " + parameters.getNeedClientAuth()
                    + " cipher " + parameters.getCipherSuites().length + " sni " + parameters.getSNIMatchers().size()
                    + " named " + parameters.getNamedGroups().length + " schemes " + parameters.getSignatureSchemes().length
                    + " application " + parameters.getApplicationProtocols().length
                    + " max packet " + parameters.getMaximumPacketSize());
            System.out.println("ssl contexts: " + SSLContext.getDefault().equals(tls) + " " + SSLContext.getDefault().getProtocol());
        } catch (Exception e) {
            System.out.println("ssl default: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage()));
        }
        for (String name : new String[] {"TLS", "TLSv1.3", "SSLv3", "SSH"}) {
            try {
                SSLContext context = SSLContext.getInstance(name);
                System.out.println("ssl " + name + ": " + context.getProtocol() + " " + context.getProvider().getName());
            } catch (Exception e) {
                System.out.println("ssl " + name + ": " + e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "none" : e.getMessage().length()));
            }
        }
    }

    static void permissions() {
        Permissions granted = new Permissions();
        granted.add(new AllPermission());
        granted.add(new RuntimePermission("exitVM"));
        granted.add(new java.io.FilePermission("/tmp/x", "read"));
        granted.add(new java.net.SocketPermission("localhost", "listen,resolve"));
        System.out.println("permissions: all " + granted.implies(new AllPermission())
                + " runtime " + granted.implies(new RuntimePermission("exitVM.1"))
                + " file " + granted.implies(new java.io.FilePermission("/tmp/other", "read"))
                + " socket " + granted.implies(new java.net.SocketPermission("localhost", "connect"))
                + " other " + granted.implies(new RuntimePermission("stopThread")));
        System.out.println("permission implies: " + new AllPermission().implies(new RuntimePermission("setIO")) + " "
                + new RuntimePermission("exitVM").implies(new RuntimePermission("exitVM.1")) + " "
                + new java.io.FilePermission("/tmp/x", "read").implies(new java.io.FilePermission("/tmp/x", "read,write"))
                + " " + granted.elements().hasMoreElements());
        System.out.println("permission classes: " + granted.getClass().getSimpleName() + " "
                + granted.elements().hasMoreElements() + " " + (new LibSecurityPermission("roma", null)).implies(new LibSecurityPermission("roma", null)));
        for (Permission each : new Permission[] {new AllPermission(), new RuntimePermission("exitVM"),
            new java.io.FilePermission("/tmp/x", "read"), new java.net.SocketPermission("localhost", "connect"),
            new LibSecurityPermission("roma", null)}) {
            System.out.println("permission each: " + each.getClass().getSimpleName() + " " + each.getName()
                    + " actions " + each.getActions() + " implies " + each.implies(each)
                    + " " + (each.implies(new AllPermission())));
        }
        Permission basic = new LibSecurityPermission("roma", "one,two");
        PermissionCollection collection = basic.newPermissionCollection();
        collection.add(basic);
        System.out.println("basic permission: " + basic.getName() + " " + basic.getActions() + " "
                + basic.implies(basic) + " " + collection.implies(basic) + " implies "
                + basic.implies(new LibSecurityPermission("roma", null)));
        Permission unnamed = new LibSecurityPermission("roma.test", null) {
            public String getActions() {
                return "all";
            }
        };
        System.out.println("custom permission: " + unnamed.getName() + " " + unnamed.getActions() + " " + unnamed.implies(unnamed)
                + " equal " + unnamed.equals(new LibSecurityPermission("roma.test", null))
                + " hash " + (unnamed.hashCode() == new LibSecurityPermission("roma.test", null).hashCode()));
        Object privileged = AccessController.doPrivileged(new java.security.PrivilegedAction<Object>() {
            public Object run() {
                return "value " + System.getProperty("java.version").length() + " " + Runtime.getRuntime().availableProcessors();
            }
        });
        System.out.println("privileged: " + privileged + " " + (privileged != null));
        String nested = AccessController.doPrivileged(new java.security.PrivilegedAction<String>() {
            public String run() {
                return AccessController.doPrivileged(new java.security.PrivilegedAction<String>() {
                    public String run() {
                        return "nested";
                    }
                });
            }
        });
        System.out.println("privileged nested: " + nested + " " + (AccessController.getContext() != null));
        try {
            AccessController.doPrivileged(new java.security.PrivilegedExceptionAction<Object>() {
                public Object run() throws java.io.IOException {
                    throw new java.io.IOException("raised");
                }
            });
            System.out.println("privileged raising: no exception");
        } catch (Exception e) {
            System.out.println("privileged raising: " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
        try {
            AccessController.doPrivileged(new java.security.PrivilegedAction<Object>() {
                public Object run() {
                    return null;
                }
            });
            System.out.println("privileged null: no exception " + (AccessController.doPrivileged(new java.security.PrivilegedAction<Object>() {
                public Object run() {
                    return "again";
                }
            }) != null));
        } catch (Exception e) {
            System.out.println("privileged null: " + e.getClass().getSimpleName());
        }
        System.out.println("security manager: " + (System.getSecurityManager() == null) + " "
                + (AccessController.getContext() != null) + " contexts "
                + AccessController.getContext().getClass().getSimpleName());
        System.out.println("protection domains: " + (LibSecurity.class.getProtectionDomain() != null) + " "
                + (LibSecurity.class.getProtectionDomain().getPermissions() != null)
                + " class " + LibSecurity.class.getProtectionDomain().getClass().getSimpleName());
        CodeSource source = LibSecurity.class.getProtectionDomain().getCodeSource();
        System.out.println("code source: " + (source == null ? "none" : source.getLocation().getProtocol()
                + " " + (source.getLocation().getFile().length() > 0)));
        System.out.println("principals: " + (System.getSecurityManager() == null) + " "
                + (new java.security.Principal[] {new LibSecurityPrincipal()}).length + " "
                + new LibSecurityPrincipal().getName());
    }

    /** A permission of our own, because BasicPermission is abstract here. */
    public static class LibSecurityPermission extends java.security.BasicPermission {
        public LibSecurityPermission(String name, String actions) {
            super(name, actions);
        }

        public boolean implies(Permission other) {
            return other != null && getName().equals(other.getName());
        }

        public String getActions() {
            return super.getActions() == null ? "none" : super.getActions();
        }
    }

    public static class LibSecurityPrincipal implements Principal {
        public String getName() {
            return "libsecurity";
        }
    }
}
