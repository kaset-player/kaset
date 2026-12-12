# Güvenlik Politikası (`kaset`)

## Güvenlik Açığı Bildirimi

Güvenlik açıklarını herkese açık issue olarak açmayın. GitHub deposundaki **Security → Advisories → Report a vulnerability** üzerinden özel olarak bildirin.

## Yayın İmza Doğrulaması

Tüm resmi `kaset` yayınları ve `latest.json` manifest dosyaları, GitHub dışında saklanan Ed25519 anahtarıyla imzalanır.

- **Ed25519 Genel Anahtar (DER SHA-256 parmak izi):**
  `ab6da6f93e661d584eec7f8f64de6609ac33adce129801a7bc8453288fc29799`

Doğrulama örneği:

```bash
openssl pkey -pubin -in kaset.pub.pem -outform DER | sha256sum
openssl pkeyutl -verify -rawin -pubin -inkey kaset.pub.pem \
  -in kaset-0.2.2-linux-amd64.tar.gz -sigfile kaset-0.2.2-linux-amd64.tar.gz.sig
```

`kaset update` bu doğrulamayı gömülü genel anahtarla Go içinde (`crypto/ed25519`) otomatik olarak yapar.
