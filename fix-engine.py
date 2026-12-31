import json, io
last = None
for l in io.open('C:/Users/rog/.claude/projects/C--Users-rog/5d9f9e6f-b3ea-4c80-9902-29644ef66234.jsonl', encoding='utf-8'):
    if 'a memory that cannot be read must not look like' in l and '"tool_use"' in l: last = l
d = json.loads(last); c = next(x['input']['command'] for x in d['message']['content'] if x.get('type') == 'tool_use' and 'a memory that cannot be read' in x['input'].get('command', ''))
s = c[c.index("python - <<'E'\n") + 15:]; s = s[:s.index('\nE\n')] + '\n'; io.open('fix-engine.py', 'w', encoding='utf-8', newline='\n').write(s); print(len(s), 'characters', s[:60])
