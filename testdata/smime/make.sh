#!/bin/sh
# Makes the signed and encrypted test emails. Everything in them is made up, and the key is used
# for nothing else. Run it in this folder, inside the tools container.
set -e
crlf() { sed 's/\r*$/\r/' > "$1"; }
head() { printf 'From: Priya Nair <priya@harbour.example>\nTo: Tom Okoro <tom@okoro.example>\nDate: Tue, 5 Mar 2024 10:00:00 +0000\nMessage-ID: <%s@harbour.example>\nMIME-Version: 1.0\n' "$1"; }
openssl req -x509 -newkey rsa:2048 -nodes -keyout key.pem -out cert.pem -days 20000 -subj '/CN=Priya Nair' \
	-addext 'subjectAltName=email:priya@harbour.example' -addext 'extendedKeyUsage=emailProtection' 2>/dev/null
openssl pkcs12 -export -inkey key.pem -in cert.pem -out priya.pfx -passout pass:test
printf 'Content-Type: multipart/mixed; boundary=in\n\n--in\nContent-Type: text/plain; charset=utf-8\n\nThe berth plan is confidential.\n--in\nContent-Type: text/plain; name=berths.txt\nContent-Disposition: attachment; filename=berths.txt\n\nBerth 4\n--in--\n' | crlf content.txt
{ head detached; echo 'Subject: Signed berth plan'; openssl cms -sign -binary -in content.txt -signer cert.pem -inkey key.pem; } | crlf detached.eml
{ head opaque; echo 'Subject: Signed in one piece'; openssl cms -sign -binary -nodetach -in content.txt -signer cert.pem -inkey key.pem; } | crlf opaque.eml
{ head encrypted; echo 'Subject: Encrypted berth plan'; openssl cms -encrypt -aes256 -binary -in content.txt cert.pem; } | crlf encrypted.eml
openssl cms -sign -binary -in content.txt -signer cert.pem -inkey key.pem | crlf inside.txt
{ head both; echo 'Subject: Signed, then encrypted'; openssl cms -encrypt -aes256 -binary -stream -in inside.txt cert.pem; } | crlf both.eml
# openssl repeats MIME-Version, and only the first one counts.
rm -f key.pem cert.pem content.txt inside.txt
