#!/bin/sh
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
# Fetches the pinned open-source model files for the optional AI services
# (deploy/compose.yaml, docs/project/AI.md, D-026) into deploy/ai/models and
# checks each against its SHA-256. A file whose hash does not match is
# deleted and the script fails: an unpinned model is never served.
#   sh deploy/ai/fetch-models.sh [cpu|vision|all]   (default cpu)
# Licences: Qwen2.5-1.5B/7B-Instruct and Qwen2.5-VL-7B-Instruct Apache-2.0,
# bge-m3 MIT. Do not substitute Qwen2.5-3B or -72B: they carry other licences.
set -eu
dir=$(cd "$(dirname "$0")" && pwd)/models
mkdir -p "$dir"
want=${1:-cpu}
hf=https://huggingface.co

fetch() { # name url sha256
  if [ -f "$dir/$1" ] && echo "$3  $dir/$1" | sha256sum -c --status; then echo "ok      $1"; return; fi
  echo "fetch   $1"
  curl -fL --retry 3 -o "$dir/$1.part" "$2"
  if ! echo "$3  $dir/$1.part" | sha256sum -c --status; then rm -f "$dir/$1.part"; echo "SHA-256 mismatch for $1" >&2; exit 1; fi
  mv "$dir/$1.part" "$dir/$1"
}

# Revisions are the repository commits the hashes were taken from (2026-10-20).
fetch qwen2.5-1.5b-instruct-q4_k_m.gguf "$hf/Qwen/Qwen2.5-1.5B-Instruct-GGUF/resolve/91cad51170dc346986eccefdc2dd33a9da36ead9/qwen2.5-1.5b-instruct-q4_k_m.gguf" 6a1a2eb6d15622bf3c96857206351ba97e1af16c30d7a74ee38970e434e9407e
fetch bge-m3-Q8_0.gguf "$hf/gpustack/bge-m3-GGUF/resolve/2d48f1737679ad900d5c26c5aad5410e9c70fdca/bge-m3-Q8_0.gguf" 950f4a8e5e19477a6d3c26d2f162233c20002c601f75e4b002e3239997821167
if [ "$want" = vision ] || [ "$want" = all ]; then
  fetch Qwen2.5-VL-7B-Instruct-Q4_K_M.gguf "$hf/ggml-org/Qwen2.5-VL-7B-Instruct-GGUF/resolve/508edd0afaa66bb9e9f40587acc2184f02daf1f6/Qwen2.5-VL-7B-Instruct-Q4_K_M.gguf" 9258bf05b12686d097ff3b6b18d968ab393649780aa2b3cd67fec43d50554392
  fetch mmproj-Qwen2.5-VL-7B-Instruct-Q8_0.gguf "$hf/ggml-org/Qwen2.5-VL-7B-Instruct-GGUF/resolve/508edd0afaa66bb9e9f40587acc2184f02daf1f6/mmproj-Qwen2.5-VL-7B-Instruct-Q8_0.gguf" 2ddb555391bae966e412deab9e07b58afa18bcc06930ba0f1c78a3695ab9e506
fi
if [ "$want" = all ]; then
  # Production chat on CPU (llama.cpp loads split GGUF files from the first part).
  fetch qwen2.5-7b-instruct-q4_k_m-00001-of-00002.gguf "$hf/Qwen/Qwen2.5-7B-Instruct-GGUF/resolve/bb5d59e06d9551d752d08b292a50eb208b07ab1f/qwen2.5-7b-instruct-q4_k_m-00001-of-00002.gguf" dfce12e3862a5283ccfb88221b48480e58745165de856439950d0f22590580db
  fetch qwen2.5-7b-instruct-q4_k_m-00002-of-00002.gguf "$hf/Qwen/Qwen2.5-7B-Instruct-GGUF/resolve/bb5d59e06d9551d752d08b292a50eb208b07ab1f/qwen2.5-7b-instruct-q4_k_m-00002-of-00002.gguf" 539cf93f78e887edea1c04e2d7d8cdaca9d01dae9c9025bcb8accbe29df3d72a
fi
# The GPU profile (vLLM) serves the original safetensors of Qwen/Qwen2.5-7B-Instruct at
# revision a09a35458c702b33eeacc393d103063234e8bc28; fetch it with the Hugging Face CLI into
# deploy/ai/models/Qwen2.5-7B-Instruct and record the file hashes before go-live.
[ -f "$(dirname "$dir")/api_key" ] || { umask 077; head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$(dirname "$dir")/api_key"; echo "created deploy/ai/api_key"; }
