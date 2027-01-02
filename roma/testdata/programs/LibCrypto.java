import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.KeyPair;
import java.security.MessageDigest;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.Signature;
import java.security.interfaces.RSAPrivateKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.RSAPrivateKeySpec;
import java.security.spec.RSAPublicKeySpec;
import java.util.Arrays;
import java.util.Base64;
import java.util.HexFormat;
import javax.crypto.Cipher;
import javax.crypto.Mac;
import javax.crypto.SecretKey;
import javax.crypto.SecretKeyFactory;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.IvParameterSpec;
import javax.crypto.spec.PBEKeySpec;
import javax.crypto.spec.SecretKeySpec;

/** MessageDigest, Mac, Cipher, PBKDF2, RSA and the encodings that go with them. */
public class LibCrypto {
    static final int[] LENGTHS = {0, 1, 7, 15, 16, 17, 55, 56, 57, 63, 64, 65, 119, 120, 127, 128, 129, 1000};

    public static void main(String[] args) throws Exception {
        digests();
        macs();
        ciphers();
        derive();
        rsa();
        encodings();
        failures();
    }

    static void line(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static String hex(byte[] b) {
        return HexFormat.of().formatHex(b);
    }

    static String text(int n) {
        StringBuilder b = new StringBuilder(n);
        for (int i = 0; i < n; i++) b.append((char) ('a' + (i % 26)));
        return b.toString();
    }

    static void digests() throws Exception {
        for (String algorithm : new String[] {"MD5", "SHA-1", "SHA-256", "SHA-512"}) {
            MessageDigest md = MessageDigest.getInstance(algorithm);
            line("digest." + algorithm + ".bytes", md.getDigestLength());
            for (int n : LENGTHS) {
                byte[] data = text(n).getBytes(StandardCharsets.US_ASCII);
                MessageDigest copy = MessageDigest.getInstance(algorithm);
                copy.update(data, 0, data.length);
                line("digest." + algorithm + "." + n, hex(copy.digest()));
            }
            MessageDigest one = MessageDigest.getInstance(algorithm);
            one.update(text(40).getBytes(StandardCharsets.US_ASCII), 0, 40);
            one.update(text(30).getBytes(StandardCharsets.US_ASCII), 0, 30);
            line("digest." + algorithm + ".split", hex(one.digest()));
            MessageDigest empty = MessageDigest.getInstance(algorithm);
            empty.update(new byte[0]);
            line("digest." + algorithm + ".reset", hex(empty.digest(text(3).getBytes(StandardCharsets.US_ASCII))));
        }
    }

    static void macs() throws Exception {
        byte[] key = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f".getBytes(StandardCharsets.US_ASCII);
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(key, "HmacSHA256"));
        for (int n : new int[] {0, 1, 32, 64, 200}) {
            byte[] out = mac.doFinal(text(n).getBytes(StandardCharsets.US_ASCII));
            line("mac." + n, hex(out));
        }
        mac.init(new SecretKeySpec(key, "HmacSHA256"));
        mac.update(text(10).getBytes(StandardCharsets.US_ASCII));
        mac.update(text(10).getBytes(StandardCharsets.US_ASCII));
        line("mac.split", hex(mac.doFinal()));
        line("mac.algorithm", mac.getAlgorithm());
        line("mac.keysize", mac.getMacLength());
        Mac shortMac = Mac.getInstance("HmacSHA256");
        shortMac.init(new SecretKeySpec(new byte[1], "HmacSHA256"));
        line("mac.short", hex(shortMac.doFinal(text(5).getBytes(StandardCharsets.US_ASCII))));
    }

    static void ciphers() throws Exception {
        byte[] key = new byte[16];
        for (int i = 0; i < key.length; i++) key[i] = (byte) (i * 5 + 1);
        byte[] iv = new byte[16];
        for (int i = 0; i < iv.length; i++) iv[i] = (byte) (i * 3 + 2);
        SecretKeySpec aes = new SecretKeySpec(key, "AES");
        for (int n : new int[] {0, 1, 15, 16, 17, 31, 32, 33, 200}) {
            byte[] plain = text(n).getBytes(StandardCharsets.US_ASCII);

            Cipher cbc = Cipher.getInstance("AES/CBC/PKCS5Padding");
            cbc.init(Cipher.ENCRYPT_MODE, aes, new IvParameterSpec(iv));
            byte[] boxed = cbc.doFinal(plain);
            Cipher back = Cipher.getInstance("AES/CBC/PKCS5Padding");
            back.init(Cipher.DECRYPT_MODE, aes, new IvParameterSpec(iv));
            line("cipher.cbc." + n, boxed.length + " " + hex(back.doFinal(boxed)) + " " + back.doFinal() .length);

            Cipher ctr = Cipher.getInstance("AES/CTR/NoPadding");
            ctr.init(Cipher.ENCRYPT_MODE, aes, new IvParameterSpec(iv));
            byte[] raw = ctr.doFinal(pad(plain));
            Cipher ctrBack = Cipher.getInstance("AES/CTR/NoPadding");
            ctrBack.init(Cipher.DECRYPT_MODE, aes, new IvParameterSpec(iv));
            line("cipher.ctr." + n, raw.length + " " + hex(ctrBack.doFinal(raw)));

            Cipher gcm = Cipher.getInstance("AES/GCM/NoPadding");
            gcm.init(Cipher.ENCRYPT_MODE, aes, new GCMParameterSpec(128, iv));
            byte[] tagged = gcm.doFinal(plain);
            Cipher gcmBack = Cipher.getInstance("AES/GCM/NoPadding");
            gcmBack.init(Cipher.DECRYPT_MODE, aes, new GCMParameterSpec(128, iv));
            line("cipher.gcm." + n, tagged.length + " " + hex(gcmBack.doFinal(tagged)));
        }
        Cipher noPad = Cipher.getInstance("AES/ECB/NoPadding");
        noPad.init(Cipher.ENCRYPT_MODE, aes);
        line("cipher.ecb.blockSize", noPad.getBlockSize());
        line("cipher.ecb.enc", hex(noPad.doFinal(iv)));
    }

    static byte[] pad(byte[] b) {
        int blocks = (b.length + 15) / 16 * 16;
        byte[] out = new byte[blocks];
        System.arraycopy(b, 0, out, 0, b.length);
        return out;
    }

    static void derive() throws Exception {
        SecretKeyFactory factory = SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256");
        for (int iterations : new int[] {1, 100, 1000}) {
            PBEKeySpec spec = new PBEKeySpec("correct horse".toCharArray(), "salt".getBytes(StandardCharsets.US_ASCII), iterations, 256);
            SecretKey key = factory.generateSecret(spec);
            line("pbkdf2." + iterations, hex(key.getEncoded()));
            line("pbkdf2." + iterations + ".algorithm", key.getAlgorithm());
        }
        PBEKeySpec spec = new PBEKeySpec(new char[0], "s".getBytes(StandardCharsets.US_ASCII), 10, 8);
        line("pbkdf2.empty", hex(factory.generateSecret(spec).getEncoded()));
        try {
            new PBEKeySpec(new char[0], new byte[0], 10, 8);
            line("pbkdf2.nosalt", "none");
        } catch (Exception e) {
            line("pbkdf2.nosalt", e.getClass().getName() + " " + e.getMessage());
        }
    }

    static void rsa() throws Exception {
        KeyPair pair = LibCryptoRsa.keyPair();
        RSAPublicKey pub = (RSAPublicKey) pair.getPublic();
        RSAPrivateKey priv = (RSAPrivateKey) pair.getPrivate();
        line("rsa.modulus", hex(pub.getModulus().toByteArray()));
        line("rsa.exponent", pub.getPublicExponent().toString());
        line("rsa.bits", pub.getModulus().bitLength());
        line("rsa.private-exponent", priv.getPrivateExponent().toString());

        Signature signer = Signature.getInstance("SHA256withRSA");
        signer.initSign(priv);
        signer.update(text(200).getBytes(StandardCharsets.UTF_8));
        byte[] signature = signer.sign();
        line("rsa.sign.length", signature.length);
        line("rsa.sign", hex(signature).substring(0, 32));

        Signature checker = Signature.getInstance("SHA256withRSA");
        checker.initVerify(pub);
        checker.update(text(200).getBytes(StandardCharsets.UTF_8));
        line("rsa.verify", checker.verify(signature));

        Signature wrong = Signature.getInstance("SHA256withRSA");
        wrong.initVerify(pub);
        wrong.update(text(201).getBytes(StandardCharsets.UTF_8));
        line("rsa.verify.wrong", wrong.verify(signature));

        Signature sha1 = Signature.getInstance("SHA1withRSA");
        sha1.initSign(priv);
        sha1.update("abc".getBytes(StandardCharsets.UTF_8));
        byte[] old = sha1.sign();
        Signature sha1Check = Signature.getInstance("SHA1withRSA");
        sha1Check.initVerify(pub);
        sha1Check.update("abc".getBytes(StandardCharsets.UTF_8));
        line("rsa.sha1", sha1Check.verify(old));

        Cipher enc = Cipher.getInstance("RSA/ECB/PKCS1Padding");
        enc.init(Cipher.ENCRYPT_MODE, pub);
        byte[] box = enc.doFinal("secret".getBytes(StandardCharsets.UTF_8));
        Cipher dec = Cipher.getInstance("RSA/ECB/PKCS1Padding");
        dec.init(Cipher.DECRYPT_MODE, priv);
        line("rsa.crypt", new String(dec.doFinal(box), StandardCharsets.UTF_8));

        Cipher oaep = Cipher.getInstance("RSA/ECB/OAEPWithSHA-256AndMGF1Padding");
        oaep.init(Cipher.ENCRYPT_MODE, pub);
        byte[] wide = oaep.doFinal("secret".getBytes(StandardCharsets.UTF_8));
        Cipher oaepBack = Cipher.getInstance("RSA/ECB/OAEPWithSHA-256AndMGF1Padding");
        oaepBack.init(Cipher.DECRYPT_MODE, priv);
        line("rsa.oaep", new String(oaepBack.doFinal(wide), StandardCharsets.UTF_8));
    }

    static void encodings() {
        byte[] data = new byte[64];
        for (int i = 0; i < data.length; i++) data[i] = (byte) (i - 32);
        String basic = Base64.getEncoder().encodeToString(data);
        String url = Base64.getUrlEncoder().encodeToString(data);
        String mime = Base64.getMimeEncoder().encodeToString(data);
        line("base64.basic.length", basic.length());
        line("base64.basic", basic);
        line("base64.url", url);
        line("base64.mime.lines", mime.split("\r\n", -1).length);
        line("base64.roundtrip", Arrays.equals(data, Base64.getDecoder().decode(basic)));
        line("base64.roundtrip.url", Arrays.equals(data, Base64.getUrlDecoder().decode(url)));
        line("base64.roundtrip.mime", Arrays.equals(data, Base64.getMimeDecoder().decode(mime)));
        line("base64.empty", Base64.getEncoder().encodeToString(new byte[0]) + "|" + Base64.getDecoder().decode("").length);
        line("base64.url-chars", Base64.getUrlEncoder().encodeToString(new byte[] {(byte) 0xfb, (byte) 0xff, (byte) 0xbf}));
        line("base64.wrap", Base64.getMimeEncoder(8, new byte[] {'|'}).encodeToString(data));
        line("hex.upper", HexFormat.of().withUpperCase().formatHex(data).substring(0, 16));
        line("hex.lower", hex(data).substring(0, 16));
        line("hex.with-separator", HexFormat.ofDelimiter(":").formatHex(new byte[] {1, 2, 3}));
        line("hex.parse", hex(HexFormat.of().parseHex("0a1b2c3d")));
    }

    static void failures() {
        try {
            MessageDigest.getInstance("MD6");
            line("fail.md6", "none");
        } catch (Exception e) {
            line("fail.md6", e.getClass().getName() + " " + e.getMessage());
        }
        try {
            Mac.getInstance("HmacSHA256").init(new SecretKeySpec(new byte[0], "HmacMD5"));
            line("fail.mac", "none");
        } catch (Exception e) {
            line("fail.mac", e.getClass().getName() + " " + e.getMessage());
        }
        try {
            Cipher.getInstance("AES/CBC/PKCS5Padding").init(Cipher.ENCRYPT_MODE, new SecretKeySpec(new byte[16], "AES"));
            line("fail.cbc-nov", "none");
        } catch (Exception e) {
            line("fail.cbc-nov", e.getClass().getName() + " " + e.getMessage());
        }
        try {
            Cipher c = Cipher.getInstance("AES/GCM/NoPadding");
            c.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(new byte[16], "AES"), new GCMParameterSpec(128, new byte[16]));
            byte[] tagged = c.doFinal(new byte[4]);
            Cipher back = Cipher.getInstance("AES/GCM/NoPadding");
            back.init(Cipher.DECRYPT_MODE, new SecretKeySpec(new byte[16], "AES"), new GCMParameterSpec(128, new byte[16]));
            tagged[tagged.length - 1] ^= 1;
            back.doFinal(tagged);
            line("fail.tag", "none");
        } catch (Exception e) {
            line("fail.tag", e.getClass().getName() + " " + e.getMessage());
        }
        try {
            Cipher blocks = Cipher.getInstance("AES/CTR/NoPadding");
            blocks.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(new byte[16], "AES"), new IvParameterSpec(new byte[16]));
            blocks.doFinal(new byte[3]);
            line("fail.blocks", "none");
        } catch (Exception e) {
            line("fail.blocks", e.getClass().getName() + " " + e.getMessage());
        }
        try {
            SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(new PBEKeySpec(new char[0], "s".getBytes(StandardCharsets.US_ASCII), 1, 8));
            line("fail.pbkdf2", "none");
        } catch (Exception e) {
            line("fail.pbkdf2", e.getClass().getName() + " " + e.getMessage());
        }
        try {
            Base64.getDecoder().decode("ab*");
            line("fail.base64", "none");
        } catch (Exception e) {
            line("fail.base64", e.getClass().getName() + " " + e.getMessage());
        }
        try {
            HexFormat.of().parseHex("abc");
            line("fail.hex", "none");
        } catch (Exception e) {
            line("fail.hex", e.getClass().getName() + " " + e.getMessage());
        }
    }

    /** A fixed key pair built from fixed primes, so every run and machine gets the same one. */
    static final class LibCryptoRsa {
        static KeyPair keyPair() throws Exception {
            BigInteger p = prime(0x1234ABCDL);
            BigInteger q = prime(0x7654321DL);
            BigInteger one = BigInteger.ONE;
            BigInteger n = p.multiply(q);
            BigInteger phi = p.subtract(one).multiply(q.subtract(one));
            BigInteger e = null;
            BigInteger d = null;
            for (long candidate : new long[] {3, 5, 17, 257, 65537}) {
                BigInteger tryE = BigInteger.valueOf(candidate);
                if (!tryE.gcd(phi).equals(one)) continue;
                e = tryE;
                d = tryE.modInverse(phi);
                break;
            }
            KeyFactory factory = KeyFactory.getInstance("RSA");
            PrivateKey priv = factory.generatePrivate(new RSAPrivateKeySpec(n, d));
            PublicKey pub = factory.generatePublic(new RSAPublicKeySpec(n, e));
            return new KeyPair(pub, priv);
        }

        /** The first prime above a fixed 384 bit constant, so the key pair never changes. */
        static BigInteger prime(long start) {
            BigInteger c = BigInteger.valueOf(start).setBit(383);
            for (int i = 0; i < 100000; i++) {
                if (c.isProbablePrime(50)) return c;
                c = c.add(BigInteger.valueOf(2));
            }
            return c;
        }
    }
}