---
title: Privacy Policy
updated: 2026-12-14
---

> This document is published in English only. The console around it is translated; this text is not.

This policy explains what OAgent stores, who receives it, how long we keep it, and how you take it out or delete it. It follows Indonesia's Personal Data Protection Law (Law No. 27 of 2022). "We" means the operator of OAgent, an individual working under the altalune.id name.

## 1. Who is responsible

There are two roles, and they depend on the data.

- **Your account data** (section 2, first list): we decide how it is used, so we are its controller.
- **Your end users' data and your content**: the messages of the people your agents talk to, their IDs, the facts your agents remember about them, and your knowledge files. You, or your organization, decide whom your agents talk to and why, so you are the controller and we process that data for you. We use it only to run OAgent for you, to keep it secure, and as the law requires. You are responsible for telling your end users how their data is used and for having a lawful basis to process it. If one of them asks us about their data, we pass the request to you and help you answer it.

## 2. What we store

About you:

- your email address, display name, picture link and language, and the ID the Altalune identity service gives you;
- when you accepted these terms and this policy, and which versions you accepted;
- the organizations and projects you belong to, your role in each, and invites, which hold the invited email address and expire after 7 days;
- API key names, scopes, expiry and last-used times; we keep only a hash of each key, never the key itself;
- your sign-in sessions, which end after 24 hours by default.

What you build:

- your organizations, projects, agents and every published version of an agent's settings and instructions;
- model provider, MCP server, web search and web tool settings, with their API keys and credentials;
- memory stores, webhooks and WhatsApp connections and their settings;
- knowledge: files you upload, pages fetched from web addresses you add, and the text chunks and embeddings made from them.

About your end users, as your processor:

- each end user's IDs: the WhatsApp phone number or WhatsApp ID, or the user ID your systems send through the API;
- conversations: messages from end users and your agents, tool calls and their results, run status, token usage and cost, and the transcripts of voice notes;
- approvals: the tool calls an agent asked to run, a preview of them, and who decided;
- memory: short facts an agent remembers about an end user, when you turn memory on for that agent.

OAgent does not keep copies of the photos and voice notes end users send. It fetches them from your GOpenWA service when an agent needs them.

For webhooks: each webhook's address and chosen events, a copy of each event sent, and a log of each delivery attempt with the receiver's response.

For email: the emails OAgent sends you, such as invites, while they wait to be sent.

Technical data: error and operational logs, kept by our hosting provider. To stop abuse we count requests per IP address, API key, account and organization for a short time.

We do not use analytics, advertising or tracking cookies.

## 3. Why we use it

- To run OAgent for you: sign you in, run your agents, answer your end users, deliver webhooks and send email. Basis: our contract with you, and, for end user data, your instructions as controller.
- To keep OAgent secure and stop abuse. Basis: our legitimate interest and our legal duties.
- To follow the law and answer lawful requests. Basis: legal obligation.

We never sell your data, use it for advertising, or use it to train AI models.

## 4. Who receives it

- **The model providers you configure** receive the conversation, the agent's instructions, remembered facts, knowledge passages, tool calls and their results each time an agent runs. They also receive voice notes and photos when an agent is set to hear or see them, and knowledge text when it is turned into embeddings. They get this under your own API keys and their own terms.
- **The MCP servers, search providers and web addresses your agents use** receive the tool calls and searches sent to them.
- **Your GOpenWA service** carries the WhatsApp messages between your agents and your end users, and WhatsApp (Meta) carries them on to the end users. If you use the GOpenWA service at openwa.altalune.id, we run it, under its own privacy policy.
- **Your webhook addresses** receive the events you choose. Events name agents, runs, threads and tools by ID and carry usage figures; invite and member events also carry email addresses and names. They do not carry message text.
- **Your systems** that call the OAgent API read the conversations of their own agents.
- **Our service providers**, only to run OAgent: Railway (servers, job queue and caches), Neon (database), Cloudflare (network and file storage), Resend (email) and the Altalune identity service (sign-in), together with the upstream identity provider you choose there, such as Google.
- **Our staff**, only as section 5 describes.
- **Authorities**, when the law requires it.

## 5. Staff access

Our staff run OAgent and its servers. Staff accounts can list every organization and its members, and can add, remove or change the role of members in any organization. Staff with access to the servers and the database can technically reach the data stored there. Staff use this access only to support you, to enforce our terms, to investigate abuse or a security problem, to keep OAgent running, or when the law requires it.

## 6. How long we keep it

OAgent keeps most data until you or we delete it. It does not delete conversations on a timer.

- **Conversations, approvals and transcripts:** until you delete the agent, or the end user they belong to. Deleting an end user deletes their own conversations and replaces their messages in group chats with a deletion note. Disconnecting a WhatsApp number does not delete its conversations.
- **End users and their IDs:** until you delete the end user.
- **Memory:** an agent keeps at most 1,000 facts per end user in a memory store, and drops the oldest past that. Facts are deleted when you delete them, the end user, the agent or the memory store.
- **Knowledge:** until you delete the document or the source. Its stored files are then removed within minutes. An upload that is never finished is removed after 1 hour.
- **Agents, settings and credentials:** until you delete them.
- **Webhook events and delivery logs:** delivery logs are deleted with their webhook. Copies of events stay until the project or organization is deleted.
- **Email:** the content is deleted once the email is sent or fails; the send record is removed after 30 days.
- **Sessions:** deleted within about an hour after they end. Invites expire after 7 days.
- **Records of which terms you accepted:** kept while your account exists.
- **Your account, organizations and projects:** while your account is active, and deleted on request (section 8).
- **Logs:** kept by our hosting provider for a limited time, then deleted.
- **Backups:** deleted data stays in our database provider's backups for up to 7 days, then it is gone.

We keep data longer only when the law requires it or to settle a dispute.

## 7. Where it is stored

Our providers in section 4, and the model providers and services you configure, may store and process data outside Indonesia. We use our providers only for the purposes in this policy and take the steps the law requires to keep your data protected there. You choose your own model providers and services, and the countries their data goes to.

## 8. Your rights

You can ask for a copy of your data, ask us to correct or delete it, withdraw consent you gave us, or object to how we use it. Much of this you can do yourself in the console: change your profile, delete agents, end users, memories, knowledge, webhooks, credentials and connections, revoke API keys, and leave an organization. To delete a project, an organization or your account, email %CONTACT%.

For anything else, email %CONTACT% from the address on your account. We may ask you to prove who you are. We answer within 3 x 24 hours, as Indonesian law requires.

If your data was handled by one of our users, for example because you talked to their agent, contact that user first, because they control that data. You can also complain to Indonesia's personal data protection authority, or to the authority where you live.

## 9. Security and breaches

We protect data with TLS in transit, encryption of stored credentials and secrets (model provider and search API keys, MCP server credentials, web tool secrets, webhook and WhatsApp connection secrets, sessions and queued email), hashing of API keys, separation between organizations inside the database, rate limits, and private storage for knowledge files. No system is perfectly safe.

If a breach exposes your personal data, we tell you, and the authority where the law requires it, within 3 x 24 hours of finding it. If the breach touches end user data you control, we tell your organization's owners in the same time, so you can tell the people affected.

## 10. Cookies

OAgent uses only the cookies it needs: one that keeps you signed in, and short-lived ones that protect sign-in. The console also keeps a few settings in your browser, such as the organizations and projects you opened recently.

## 11. Children

OAgent is not for anyone under 18. We do not knowingly keep an account for a child. If you think a child has an account, tell us at %CONTACT% and we will delete it.

## 12. Changes

We may update this policy. Each version shows its date at the top of this page. When we publish a new version, OAgent asks you to accept it the next time you use the console.

## 13. Contact

Send privacy questions and requests to %CONTACT%.
