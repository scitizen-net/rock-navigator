#!/bin/sh
# Builds assets/linux/tesseract.gz: Tesseract as one static file that needs
# nothing on the player's computer, and fetches the English letters for it.
# Needs git, cmake, a C++ compiler. Run it only to change the version.
set -eu
out=$(cd "$(dirname "$0")/.." && pwd)/assets/linux
work=${1:?a folder to build in}
mkdir -p "$out" "$work"
cd "$work"
[ -d leptonica ] || git clone -q --depth 1 -b 1.85.0 https://github.com/DanBloomberg/leptonica
[ -d tesseract ] || git clone -q --depth 1 -b 5.5.1 https://github.com/tesseract-ocr/tesseract
cmake -S leptonica -B lb -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$work/root" -DBUILD_SHARED_LIBS=OFF -DSW_BUILD=OFF -DBUILD_PROG=OFF \
	-DENABLE_ZLIB=OFF -DENABLE_PNG=OFF -DENABLE_GIF=OFF -DENABLE_JPEG=OFF -DENABLE_TIFF=OFF -DENABLE_WEBP=OFF -DENABLE_OPENJPEG=OFF >/dev/null
cmake --build lb -j "$(nproc)" --target install >/dev/null
cmake -S tesseract -B tb -DCMAKE_BUILD_TYPE=Release -DCMAKE_PREFIX_PATH="$work/root" -DBUILD_SHARED_LIBS=OFF -DSW_BUILD=OFF -DBUILD_TRAINING_TOOLS=OFF \
	-DBUILD_TESTS=OFF -DDISABLE_CURL=ON -DDISABLE_ARCHIVE=ON -DDISABLE_TIFF=ON -DOPENMP_BUILD=OFF -DGRAPHICS_DISABLED=ON -DENABLE_NATIVE=OFF \
	-DCMAKE_EXE_LINKER_FLAGS=-static >/dev/null
cmake --build tb -j "$(nproc)" --target tesseract >/dev/null
strip -o tesseract.bin tb/bin/tesseract
gzip -9nc tesseract.bin > "$out/tesseract.gz"
curl -sSfL -o eng https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/4.1.0/eng.traineddata
gzip -9nc eng > "$out/eng.traineddata.gz"
cp tesseract/LICENSE "$out/tesseract-LICENSE.txt"
ls -l "$out"
