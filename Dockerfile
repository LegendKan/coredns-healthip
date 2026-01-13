# Build stage
FROM golang:1.21-alpine AS builder

RUN apk add --no-cache git make

WORKDIR /build

# Clone CoreDNS
RUN git clone --depth 1 https://github.com/coredns/coredns.git

# Copy plugin source
COPY . /build/coredns-healthip/

WORKDIR /build/coredns/

# Add healthip plugin to plugin.cfg (after file plugin)
RUN sed -i '/^file:file$/a healthip:github.com/yourname/coredns-healthip' plugin.cfg

# Replace module path for local development
RUN go mod edit -replace github.com/yourname/coredns-healthip=/build/coredns-healthip

# Generate and build
RUN go generate && go build -o coredns

# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates libcap

# Copy binary
COPY --from=builder /build/coredns/coredns /usr/local/bin/coredns

# Set capabilities for ICMP
RUN setcap cap_net_raw+ep /usr/local/bin/coredns

# Create config directory
RUN mkdir -p /etc/coredns

# Default Corefile
RUN echo '.:53 {\n    whoami\n    log\n}' > /etc/coredns/Corefile

EXPOSE 53 53/udp 9153

ENTRYPOINT ["coredns"]
CMD ["-conf", "/etc/coredns/Corefile"]
