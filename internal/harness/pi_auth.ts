// Written by Bifrost. It asks for the "bifrost" provider's credential before each
// model request and keeps it in memory, so Pi stores none and a refreshed
// Enterprise SSO token is used without a restart.
import { execFile } from "node:child_process";
import { createProvider, openAICompletionsApi } from "@earendil-works/pi-ai/compat";

// The command `bifrost configure pi` saved. A Bifrost launch passes its own in
// BIFROST_PI_AUTH_COMMAND, which applies only to the agent directory named by
// BIFROST_PI_AUTH_DIR. An empty command means there is no credential to send.
const configured: string[] = [];

function run(command: string[], signal?: AbortSignal): Promise<string> {
	const [file, ...args] = command;
	return new Promise((resolve, reject) => {
		execFile(file, args, { signal }, (error, stdout, stderr) => {
			if (error) reject(new Error(stderr.trim() || error.message));
			else resolve(stdout.trim());
		});
	});
}

export default function (pi: any) {
	const { BIFROST_PI_AUTH_COMMAND, BIFROST_PI_AUTH_DIR, PI_CODING_AGENT_DIR } = process.env;
	const launched = BIFROST_PI_AUTH_DIR === PI_CODING_AGENT_DIR ? BIFROST_PI_AUTH_COMMAND : undefined;
	const command: string[] = launched ? JSON.parse(launched) : configured;
	pi.registerProvider(
		createProvider({
			id: "bifrost",
			name: "Bifrost",
			auth: {
				apiKey: {
					name: "Bifrost",
					// Availability must not run the command.
					check: async () => ({ type: "api_key", source: "bifrost" }),
					resolve: async ({ signal }) => ({
						auth: { apiKey: command.length ? await run(command, signal) : "bifrost-extension" },
						source: "bifrost",
					}),
				},
			},
			models: [],
			api: openAICompletionsApi(),
		}),
	);
}
