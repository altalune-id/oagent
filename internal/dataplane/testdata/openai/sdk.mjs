// NOTE: run by openai_sdk_test.go; the SDK is the one apps/runtime installs.
import { createRequire } from 'node:module';
import process from 'node:process';

const require = createRequire(new URL('../../../../apps/runtime/package.json', import.meta.url));
const { default: OpenAI } = require('openai');

let attempts = 0;
const client = new OpenAI({
  apiKey: process.env.OAGENT_KEY,
  baseURL: process.env.OAGENT_BASE_URL,
  fetch: (url, init) => {
    attempts++;
    return fetch(url, init);
  },
});

const ask = { model: 'AGENTpub', messages: [{ role: 'user', content: 'hello' }] };

async function collect(stream) {
  let text = '';
  let finish = null;
  let usage = null;
  for await (const chunk of stream) {
    text += chunk.choices[0]?.delta?.content ?? '';
    finish = chunk.choices[0]?.finish_reason ?? finish;
    usage = chunk.usage ?? usage;
  }
  return { text, finish, total: usage?.total_tokens ?? null };
}

const scenarios = {
  models: async () => ({ ids: (await client.models.list()).data.map(m => m.id) }),
  create: async () => {
    const { data, response } = await client.chat.completions.create(ask).withResponse();
    return {
      text: data.choices[0].message.content,
      finish: data.choices[0].finish_reason,
      total: data.usage.total_tokens,
      run: response.headers.get('oagent-run-id'),
    };
  },
  stream: async () => collect(await client.chat.completions.create({ ...ask, stream: true, stream_options: { include_usage: true } })),
  failStream: async () => collect(await client.chat.completions.create({ ...ask, stream: true })),
  abort: async () => {
    const stream = await client.chat.completions.create({ ...ask, stream: true });
    for await (const chunk of stream) {
      if (chunk.choices[0]?.delta?.content) {
        stream.controller.abort();
      }
    }
    return {};
  },
};

let out;
try {
  out = await scenarios[process.env.OAGENT_SCENARIO]();
}
catch (err) {
  out = { error: err.constructor.name, status: err.status ?? null, code: err.code ?? null };
}
process.stdout.write(JSON.stringify({ ...out, attempts }));
