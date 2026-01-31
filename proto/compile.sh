#!/bin/sh
# proto 产物的生成逻辑统一由 Makefile 维护（make generate-proto），
# 本脚本只作为兼容入口转发，避免两条生成路径产生漂移。
set -e
cd "$(dirname "$0")/.."
exec make generate-proto
