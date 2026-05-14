#!/bin/bash
set -e

echo "=== CAS Single Sign-On Setup ==="
echo ""

# Check /etc/hosts
echo "1. Add the following entries to /etc/hosts:"
echo ""
echo "   127.0.0.1 cas.qiandu.com"
echo "   127.0.0.1 www.qiandu.com"
echo "   127.0.0.1 mail.qiandu.com"
echo ""
echo "   Run: sudo sh -c 'echo \"127.0.0.1 cas.qiandu.com www.qiandu.com mail.qiandu.com\" >> /etc/hosts'"
echo ""

# Create data directory
echo "2. Creating data directory..."
mkdir -p data
echo "   Done: ./data/"
echo ""

# Build
echo "3. Building binaries..."
go build -o bin/casserver ./cmd/casserver
go build -o bin/webapp ./cmd/webapp
go build -o bin/mailapp ./cmd/mailapp
echo "   Done: bin/casserver, bin/webapp, bin/mailapp"
echo ""

echo "=== Setup Complete ==="
echo ""
echo "To start the services, open 3 terminals and run:"
echo ""
echo "  Terminal 1: ./bin/casserver"
echo "  Terminal 2: ./bin/webapp"
echo "  Terminal 3: ./bin/mailapp"
echo ""
echo "Or use go run:"
echo ""
echo "  Terminal 1: go run ./cmd/casserver"
echo "  Terminal 2: go run ./cmd/webapp"
echo "  Terminal 3: go run ./cmd/mailapp"
echo ""
echo "Test the SSO flow:"
echo "  1. Visit http://www.qiandu.com:8081/private"
echo "  2. Login with admin/admin123 or zhangsan/123456"
echo "  3. Visit http://mail.qiandu.com:8082/private (auto-login via SSO)"
echo "  4. Visit http://cas.qiandu.com:8443/logout (single logout)"
