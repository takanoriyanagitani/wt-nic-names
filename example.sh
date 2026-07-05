#!/bin/bash

wsm=./opt.wasm
wsm=./listnic.wasm

ENV_WASM_PATH="${wsm}" ./cmd/listnic/listnic
