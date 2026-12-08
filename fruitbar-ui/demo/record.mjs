import { execFileSync } from 'node:child_process';
import { copyFile, mkdir, readdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { resolveFFmpegExecutable } from './ffmpeg.mjs';

const ui = fileURLToPath(new URL('../', import.meta.url));
const destination = path.resolve(ui, '../docs/demo');
const ffmpeg = resolveFFmpegExecutable(process.env.FFMPEG_PATH || 'ffmpeg');
// Check video tooling before the browser creates any demo records.
const filters = execFileSync(ffmpeg, ['-hide_banner', '-filters'], { encoding: 'utf8' });
if (!/\bass\s+V->V/.test(filters)) throw new Error('FFmpeg must include the libass subtitle filter.');
execFileSync(process.execPath, [path.join(ui, 'node_modules/playwright/cli.js'), 'test', '--config', 'playwright.demo.config.js'], { cwd: ui, stdio: 'inherit' });

// Publish artifacts only after the journey AND its cleanup have succeeded.
const raw = path.join(ui, 'test-results/portfolio');
const metadataFiles = (await readdir(raw, { recursive: true })).filter(file => path.basename(file) === 'scenes.json');
if (metadataFiles.length !== 1) throw new Error('Expected exactly one completed recording.');
const metadataFile = path.join(raw, metadataFiles[0]);
const { scenes, end } = JSON.parse(await readFile(metadataFile, 'utf8'));
const work = path.dirname(metadataFile);
// Playwright moves the context's temporary video into the test output on teardown.
const videos = (await readdir(work)).filter(file => file.endsWith('.webm'));
if (videos.length !== 1) throw new Error('Expected exactly one finalized browser video.');
const video = path.join(work, videos[0]);
const clock = (seconds, digits = 3) => {
  const rounded = Math.round(seconds * 10 ** digits);
  const whole = Math.floor(rounded / 10 ** digits);
  return `${String(Math.floor(whole / 3600)).padStart(2, '0')}:${String(Math.floor(whole / 60) % 60).padStart(2, '0')}:${String(whole % 60).padStart(2, '0')}.${String(rounded % 10 ** digits).padStart(digits, '0')}`;
};
const cues = scenes.map((scene, i) => ({ ...scene, start: i ? scene.start : 0, end: scenes[i + 1]?.start ?? end }));
const ass = `[Script Info]
ScriptType: v4.00+
PlayResX: 1280
PlayResY: 900
WrapStyle: 2
[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Default,Arial,24,&H00FFFFFF,&H00FFFFFF,&H001D2310,&H001D2310,0,0,0,0,100,100,0,0,1,0,0,2,24,24,20,1
[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
${cues.map(cue => `Dialogue: 0,${clock(cue.start, 2)},${clock(cue.end, 2)},Default,,0,0,0,,{\\b1}${cue.title}\\N{\\b0}${cue.description}`).join('\n')}
`;
await writeFile(path.join(work, 'captions.ass'), ass);
const runFFmpeg = args => execFileSync(ffmpeg, ['-hide_banner', '-loglevel', 'error', '-y', ...args], { cwd: work, stdio: 'inherit' });
runFFmpeg(['-i', video, '-vf', 'pad=1280:900:0:0:color=0x10231d,ass=captions.ass', '-t', String(end), '-an', '-c:v', 'libx264', '-preset', 'medium', '-crf', '22', '-pix_fmt', 'yuv420p', '-movflags', '+faststart', 'fruitbar-demo.mp4']);
runFFmpeg(['-ss', String(scenes[2].start + 6), '-i', 'fruitbar-demo.mp4', '-frames:v', '1', '-q:v', '2', 'poster.jpg']);
await mkdir(destination, { recursive: true });
for (const file of ['fruitbar-demo.mp4', 'poster.jpg']) await copyFile(path.join(work, file), path.join(destination, file));
await writeFile(path.join(destination, 'captions.vtt'), `WEBVTT\n\n${cues.map(cue => `${clock(cue.start)} --> ${clock(cue.end)}\n${cue.title}\n${cue.description}\n`).join('\n')}`);
await writeFile(path.join(destination, 'transcript.md'), `# Demo transcript\n\nSilent recording of the local Docker app, with captions below the browser viewport. [Watch the video](fruitbar-demo.mp4).\n\n${cues.map(cue => `- **${clock(cue.start).slice(3, 8)} — ${cue.title}**: ${cue.description}`).join('\n')}\n`);
console.log(`Saved ${Math.round(end)}-second demo, poster, captions, and transcript to docs/demo.`);
