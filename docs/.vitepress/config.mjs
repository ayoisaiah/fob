import { defineConfig } from "vitepress";

// https://vitepress.dev/reference/site-config
export default defineConfig({
	title: "fob",
	description: "fob documentation — TOTP authenticator for the terminal",
	head: [["link", { rel: "icon", type: "image/png", href: "/fob.png" }]],
	themeConfig: {
		// https://vitepress.dev/reference/default-theme-config
		nav: [
			{ text: "Home", link: "/" },
			{ text: "Guide", link: "/guide/getting-started" },
			{ text: "Reference", link: "/reference/cli-options" },
		],

		sidebar: [
			{
				text: "Introduction",
				items: [
					{ text: "What is fob?", link: "/guide/what-is-fob" },
					{ text: "Getting Started", link: "/guide/getting-started" },
				],
			},
			{
				text: "Using fob",
				items: [
					{ text: "Enrolling Accounts", link: "/guide/enrolling-accounts" },
					{ text: "Generating Codes", link: "/guide/generating-codes" },
					{ text: "Interactive TUI", link: "/guide/tui" },
					{ text: "Managing Vaults", link: "/guide/managing-vaults" },
				],
			},
			{
				text: "Security & Backups",
				items: [
					{ text: "OS Keychain Unlock", link: "/guide/keychain" },
					{ text: "Import & Export", link: "/guide/import-export" },
					{ text: "Configuration", link: "/guide/configuration" },
					{ text: "Security Model", link: "/guide/security" },
				],
			},
			{
				text: "Reference",
				items: [
					{ text: "Command-Line Options", link: "/reference/cli-options" },
					{ text: "Environment Variables", link: "/reference/env-variables" },
					{ text: "Exit Codes", link: "/reference/exit-codes" },
					{ text: "Changelog", link: "/reference/changelog" },
				],
			},
		],

		socialLinks: [{ icon: "github", link: "https://github.com/ayoisaiah/fob" }],
	},
	markdown: {
		config(md) {
			const defaultCodeInline = md.renderer.rules.code_inline;
			md.renderer.rules.code_inline = (tokens, idx, options, env, self) => {
				tokens[idx].attrSet("v-pre", "");
				return defaultCodeInline(tokens, idx, options, env, self);
			};
		},
	},
});
