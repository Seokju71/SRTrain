GOTOOLCHAIN ?= local
UNAME_S := $(shell uname -s)

ifeq ($(UNAME_S),Darwin)
  export MACOSX_DEPLOYMENT_TARGET := 12.0
  RPATH_FLAG := -Wl,-rpath,@executable_path/lib
else
  RPATH_FLAG := -Wl,-rpath,'$$ORIGIN/lib'
endif

LDFLAGS := -extldflags "$(RPATH_FLAG)"

.PHONY: cli gui test package app dmg clean

cli:
	GOTOOLCHAIN=$(GOTOOLCHAIN) CGO_ENABLED=1 go build -ldflags '$(LDFLAGS)' -o srtrain-cli ./cmd/srtrain-cli

gui:
	GOTOOLCHAIN=$(GOTOOLCHAIN) CGO_ENABLED=1 go build -ldflags '$(LDFLAGS)' -o srtrain ./cmd/srtrain

test:
	GOTOOLCHAIN=$(GOTOOLCHAIN) go test ./...

package: gui cli
	rm -rf dist/SRTrain
	mkdir -p dist/SRTrain/lib dist/SRTrain/models/sense-voice
	cp srtrain dist/SRTrain/srtrain
	cp lib/libsherpa-onnx-c-api.dylib dist/SRTrain/lib/
	cp lib/libonnxruntime.dylib dist/SRTrain/lib/
	cp models/silero_vad.onnx dist/SRTrain/models/
	cp models/sense-voice/model.int8.onnx dist/SRTrain/models/sense-voice/
	cp models/sense-voice/tokens.txt dist/SRTrain/models/sense-voice/
	if [ -f ffmpeg ]; then cp ffmpeg dist/SRTrain/ffmpeg; fi
	if [ -f ffprobe ]; then cp ffprobe dist/SRTrain/ffprobe; fi
ifeq ($(UNAME_S),Darwin)
	@for rp in $$(otool -l dist/SRTrain/srtrain | awk '/cmd LC_RPATH/{f=1;next} f && /path /{print $$2; f=0}'); do \
		if [ "$$rp" != "@executable_path/lib" ]; then \
			echo "Removing rpath: $$rp"; \
			install_name_tool -delete_rpath "$$rp" dist/SRTrain/srtrain; \
		fi; \
	done
endif

app: gui
ifeq ($(UNAME_S),Darwin)
	rm -rf dist/SRTrain.app
	mkdir -p dist/SRTrain.app/Contents/MacOS/lib dist/SRTrain.app/Contents/Resources/models/sense-voice
	cp packaging/macos/Info.plist dist/SRTrain.app/Contents/Info.plist
	cp packaging/macos/AppIcon.icns dist/SRTrain.app/Contents/Resources/AppIcon.icns
	cp srtrain dist/SRTrain.app/Contents/MacOS/srtrain
	chmod +x dist/SRTrain.app/Contents/MacOS/srtrain
	cp lib/libsherpa-onnx-c-api.dylib dist/SRTrain.app/Contents/MacOS/lib/
	cp lib/libonnxruntime.dylib dist/SRTrain.app/Contents/MacOS/lib/
	cp models/silero_vad.onnx dist/SRTrain.app/Contents/Resources/models/
	cp models/sense-voice/model.int8.onnx dist/SRTrain.app/Contents/Resources/models/sense-voice/
	cp models/sense-voice/tokens.txt dist/SRTrain.app/Contents/Resources/models/sense-voice/
	if [ -f ffmpeg ]; then cp ffmpeg dist/SRTrain.app/Contents/Resources/ffmpeg; chmod +x dist/SRTrain.app/Contents/Resources/ffmpeg; fi
	if [ -f ffprobe ]; then cp ffprobe dist/SRTrain.app/Contents/Resources/ffprobe; chmod +x dist/SRTrain.app/Contents/Resources/ffprobe; fi
	@for rp in $$(otool -l dist/SRTrain.app/Contents/MacOS/srtrain | awk '/cmd LC_RPATH/{f=1;next} f && /path /{print $$2; f=0}'); do \
		if [ "$$rp" != "@executable_path/lib" ]; then \
			echo "Removing rpath: $$rp"; \
			install_name_tool -delete_rpath "$$rp" dist/SRTrain.app/Contents/MacOS/srtrain; \
		fi; \
	done
else
	@echo "app target is macOS only"
	@exit 1
endif

dmg: app
ifeq ($(UNAME_S),Darwin)
	rm -rf dist/dmg-staging dist/SRTrain.dmg
	mkdir -p dist/dmg-staging
	cp -R dist/SRTrain.app dist/dmg-staging/SRTrain.app
	ln -s /Applications dist/dmg-staging/Applications
	hdiutil create -volname "SRTrain" -srcfolder dist/dmg-staging -ov -format UDZO dist/SRTrain.dmg
	rm -rf dist/dmg-staging
else
	@echo "dmg target is macOS only"
	@exit 1
endif

clean:
	rm -f srtrain srtrain-cli
	rm -rf dist
