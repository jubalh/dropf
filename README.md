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

1. Copy or edit `config.json` and place it next to the binary to configure the storage path and users.
2. Ensure the `static` and `templates` directories are placed next to the binary.
3. Run the binary:

```sh
./dropf
```

By default, dropf listens on port `9090`. You can specify a custom port with the `-port` flag:

```sh
./dropf -port 8080
```

## Screenshots

<img src="https://raw.githubusercontent.com/jubalh/dropf/master/screenshots/dropf-1.png">
<img src="https://raw.githubusercontent.com/jubalh/dropf/master/screenshots/dropf-2.png">
