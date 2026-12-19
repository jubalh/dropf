# dropf

*Drop your files*

<img src="https://raw.githubusercontent.com/jubalh/dropf/master/static/images/dropf.png" height="100">

dropf can be used to quickly upload files to your server and share them with others.  
It is meant as a private replacement for things like MegaUpload, imgur or Dropbox.

The goal is to have this easily managable over ssh on the server side.
Configuration should be in a simple file.

It is for people who like to share files by uploading them (with scp, for example) but sometimes not having a terminal at hand, or having friends who don't know how to use ssh.

For this reason files will be directly stored in a users directory for association.

## Installation

```sh
go install github.com/jubalh/dropf@latest
```

Or build from source:

```sh
git clone https://github.com/jubalh/dropf.git
cd dropf
go build
```

## Usage

1. Copy `config.json.example` to `config.json` and configure the storage path and users:

```sh
cp config.json.example config.json
```

2. Ensure the `static` and `templates` directories are placed next to the binary.
3. Run the binary:

```sh
./dropf
```

By default, dropf listens on port `9090`. You can specify a custom port with the `-port` flag:

```sh
./dropf -port 8080
```

To log submitted passwords during failed login attempts for debugging or auditing, use `-log-detailed-fail`:

```sh
./dropf -log-detailed-fail
```

To include client IP addresses on successful and failed login attempts, use `-log-ip`:

```sh
./dropf -log-ip
```

You can also customize the maximum upload size in megabytes using `-max-upload` (default `100`, use `0` for unlimited):

```sh
./dropf -max-upload 500
```

Individual users can also be granted unlimited uploads or custom limits directly in `config.json`:

```json
{
  "name": "gandalf",
  "password": "mellon",
  "unlimited_upload": true
}
```

### TLS / HTTPS (Let's Encrypt / Custom Certificates)

To enable HTTPS directly, pass the paths to your TLS certificate and private key using the `-cert` and `-key` flags:

```sh
./dropf -cert /etc/letsencrypt/live/example.com/fullchain.pem -key /etc/letsencrypt/live/example.com/privkey.pem
```

When TLS is active, session cookies automatically use the `Secure` flag to ensure they are only transmitted over encrypted connections.

### Running Behind an Nginx Reverse Proxy

When deploying in production, you can bind dropf to localhost and let Nginx manage TLS termination and certificate renewal:

1. Run dropf listening only on `127.0.0.1`:

```sh
./dropf -host 127.0.0.1 -port 9090
```

2. Configure Nginx:

```nginx
server {
    listen 80;
    server_name dropf.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl http2;
    server_name dropf.example.com;

    ssl_certificate /etc/letsencrypt/live/dropf.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/dropf.example.com/privkey.pem;

    # Disable body size limit to allow large/unlimited uploads (or set e.g. 500M)
    client_max_body_size 0;

    # Generous timeouts for uploading large files and videos
    client_body_timeout 600s;
    proxy_read_timeout 600s;
    proxy_send_timeout 600s;

    location / {
        proxy_pass http://127.0.0.1:9090;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

## Screenshots

<img src="https://raw.githubusercontent.com/jubalh/dropf/master/screenshots/dropf-1.png">
<img src="https://raw.githubusercontent.com/jubalh/dropf/master/screenshots/dropf-2.png">
