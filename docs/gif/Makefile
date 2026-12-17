.PHONY: build demo
build:
	cd ../../ && vhs --output docs/gif docs/gif/mcp-demo.tape

# README demo: ast-metrics in the terminal, then a tour of the HTML report.
# Needs vhs, ffmpeg, node and Google Chrome (or CHROME=/path/to/chromium).
# The project is cloned to a short path because the terminal prints it.
DEMO_DIR := /tmp/ast-metrics
DEMO_BIN := $(abspath ../../bin)

demo:
	$(MAKE) -C ../.. build-go
	rm -rf build "$(DEMO_DIR)"
	mkdir -p build
	git clone -q ../.. "$(DEMO_DIR)"
	rm -f "$(DEMO_DIR)/.ast-metrics.dist.yaml"
	printf 'sources:\n  - ./\n' > "$(DEMO_DIR)/.ast-metrics.yaml"
	DEMO_DIR="$(DEMO_DIR)" DEMO_BIN="$(DEMO_BIN)" vhs demo-cli.tape
	npm i --no-save --no-package-lock --no-audit --no-fund --prefix . playwright-core@1.62.1
	node demo-report.mjs "$(DEMO_DIR)/report" build
	ffmpeg -v error -y -i build/demo-cli.mp4 -ss 0.4 -i build/page@*.webm -filter_complex \
	  "[0:v]fps=25,settb=AVTB[a];[1:v]fps=25,settb=AVTB[b]; \
	   [a][b]xfade=transition=fade:duration=0.5:offset=$$(ffprobe -v error -show_entries format=duration -of csv=p=0 build/demo-cli.mp4 | awk '{print $$1-0.5}'), \
	   fps=10,scale=960:-1:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=96:stats_mode=diff[p];[s1][p]paletteuse=dither=none:diff_mode=rectangle" \
	  ../demo.gif
	@ls -la ../demo.gif
