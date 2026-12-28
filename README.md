# Description  
It is simple web-app viewer of OpenVPN connections  
![example](example.png)

# Build
Go need to be [installed](https://go.dev/doc/install). Simply run:

```
make
```

The build uses `-tags nomsgpack`: the msgpack binding of gin is not used here, and skipping it keeps the compiler out of memory on small machines.

# Usage
If there is no timestamps in your openvpn logs, you should remove *--suppress-timestamps* from openvpn launch command (maybe in */etc/systemd/system/multi-user.target.wants/openvpn-server@server.service*)

The log must also contain disconnect messages, so keep *--verb 3* or higher: with a lower verbosity OpenVPN does not log client disconnects at all and sessions stay "in progress" forever.

A session is treated as finished when the log contains any of:

* `SIGUSR1[...] received, client-instance restarting` (ping-restart, remote exit, connection reset)
* `SIGTERM[...]` / `SIGHUP[...] received, client-instance exiting` (explicit exit, auth failure, `ovpn-dco: ping expired`)
* `Connection reset, restarting`, `Inactivity timeout`, fatal TLS/decryption errors
* `MULTI: new connection by client '...' will cause previous active sessions ... to be dropped`
* a new connection of the same user (unless `duplicate_cn` is set) or a server restart

```
ovpn-stat [-c configFile] [-h] [-v]
  -c string
        Path to config file (default "config.yml")
  -h    Show this help
  -v    Show version information
```

# Config  

```
server:
  log: path_to_log
  port: port_to_listen
  duplicate_cn: false

auth:
  username: user
  password: password

```

`duplicate_cn` must match the `--duplicate-cn` option of your OpenVPN server. With the default `false` a new connection of a user closes his previous sessions, because OpenVPN keeps only one session per user. Set it to `true` if the same user may be connected from several devices at once.

Leave `auth` empty to disable basic authentication.

# Tests

```
go test ./...
```

# Systemd  
Edit ovpn-stat.service. Then:  

```
sudo cp ovpn-stat.service /etc/systemd/system/ovpn-stat.service
sudo systemctl daemon-reload
sudo systemctl enable ovpn-stat
sudo systemctl start ovpn-stat
```
