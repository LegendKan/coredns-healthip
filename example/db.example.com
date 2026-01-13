$ORIGIN example.com.
$TTL 60

; SOA Record
@       IN  SOA ns1.example.com. admin.example.com. (
            2024011301  ; Serial (YYYYMMDDNN)
            3600        ; Refresh (1 hour)
            600         ; Retry (10 minutes)
            86400       ; Expire (1 day)
            60          ; Minimum TTL (1 minute)
        )

; Name Servers
@       IN  NS  ns1.example.com.
@       IN  NS  ns2.example.com.

; Name Server A Records
ns1     IN  A   10.0.0.1
ns2     IN  A   10.0.0.2

; Web Servers - Multiple IPs for load balancing
; Unhealthy IPs will be automatically filtered by healthip plugin
www     IN  A   192.168.1.10
www     IN  A   192.168.1.11
www     IN  A   192.168.1.12
www     IN  A   192.168.1.13

; API Servers
api     IN  A   10.0.1.1
api     IN  A   10.0.1.2
api     IN  A   10.0.1.3

; Database Servers
db      IN  A   10.0.2.1
db      IN  A   10.0.2.2

; Mail Server
mail    IN  A   10.0.3.1
@       IN  MX  10 mail.example.com.

; CNAME Records
ftp     IN  CNAME   www.example.com.
cdn     IN  CNAME   www.example.com.
