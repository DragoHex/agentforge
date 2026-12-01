# Aishwarya Srinivasan fine-tuning vs prompt engineering

Source: https://aishwaryasrinivasan.substack.com/p/fine-tuning-vs-prompt-engineering

Fetched from: https://aishwaryasrinivasan.substack.com/p/fine-tuning-vs-prompt-engineering

## Extracted Text

Fine-Tuning vs Context Engineering: A 2026 decision framework 

AI with Aish 

Subscribe Sign in 

Fine-Tuning vs Prompt Engineering: A 2026 decision framework 

Aishwarya Srinivasan 

May 23, 2026 
∙ Paid 

9 
1 

Share 

Your model is smart. It’s just not doing what you want. Here’s how to figure out which lever to actually pull, without burning a quarter’s budget on the wrong one. 

Every team building on LLMs eventually hits the same wall. The model is capable . It can clearly do the task. But it keeps drifting. The tone is off. The JSON breaks one call in twenty. It refuses things it shouldn’t, or rambles when you wanted three words. So you ask the obvious question: do I need to fine-tune this? 

Usually the answer is no. But “usually no” is not a strategy, and the cost of guessing wrong is real. Guess one way and you’ve spent weeks of GPU time and frozen yourself to a model checkpoint you can’t easily update. Guess the other way and you’ve built a brittle 4,000-token prompt that falls over the moment the base model updates. 

This post is a decision framework. We’ll walk through the three real options (prompt engineering, adapters, and full fine-tuning), plus the two things that quietly reshaped the whole conversation in 2026: retrieval and reinforcement fine-tuning. By the end you should be able to look at a misbehaving model and know, fairly confidently, which lever to pull. 

To additionally learn more about Fine Tuning, check out my blog on it . 

Index 

Start Here: Is Your Problem About Form or Facts? 

Prompt Engineering: Steering the Model Without Touching Its Weights 

Fine-Tuning: Baking Behavior Directly Into the Model Weights 

Adapters and LoRA: The Parameter-Efficient Middle Path 

The Adaptation Spectrum: From Reversible Prompts to Sticky Weights 

What Changed in 2026: Retrieval and Reinforcement Fine-Tuning 

The Decision Framework: A Flowchart You Can Run Against Real Problems 

Side-by-Side: Cost, Data, Speed, and Lock-In Compared 

Common Anti-Patterns That Quietly Waste Time and Budget 

Putting It Together: One Product, Three Problems, Three Answers 

Linkstash: Papers, Tools, and Docs Worth Bookmarking 

1. Start Here: Is Your Problem About Form or Facts? 

Before any technique, ask this: is my problem about form or about facts 

Form means behavior: tone, structure, output schema, refusal patterns, reasoning style, “sound like our brand, not a generic assistant.” Facts means knowledge: product details, policies, last week’s pricing, the contents of your docs. 

This single distinction does most of the work. Facts that change belong in retrieval , not in weights. Form that is stable , meaning you’ve genuinely decided how the model should behave, is a candidate for fine-tuning . And form that’s still in flux belongs in a prompt , because writing an unstable preference into model weights is just an expensive way to lock in a decision you haven’t made yet. 

Hold onto that. Everything below is a refinement of it. 

AI with Aish is a reader-supported publication. To receive new posts and support my work, consider becoming a free or paid subscriber. 

Subscribe 

2. Prompt Engineering: Steering the Model Without Touching Its Weights 

Prompt engineering is changing the model’s behavior by changing its input : the system prompt, instructions, examples, and context you send at inference time. The weights never move 

It is wildly underrated. Prompt engineering in 2026 is far more powerful than most people assume, and the toolbox has matured well past “write a nice instruction.” You have few-shot examples, chain-of-thought scaffolding, structured system prompts with rich role context, strict JSON-schema-constrained decoding, self-consistency, and ReAct-style tool-use loops. Most teams who think they need fine-tuning have simply not exhausted this layer. 

Why start here, always: 

Zero training cost and instant iteration. You change a string, you see the result. 

Fully reversible. Bad idea? Delete the line. 

Portable. It works on closed APIs you can’t fine-tune, and survives base-model upgrades (mostly). 

Where it breaks down: 

Brittleness. A 4,000-token prompt holding fifteen rules is a Jenga tower. Rule #12 quietly stops being obeyed when you add rule #16. 

Per-call cost. Every instruction and example is tokens you pay for on every single request , forever. 

The ceiling. Some things just won’t stick. Deeply consistent tone, or domain-specific reasoning that needs to be internalized rather than read , eventually slips past a point no amount of prompting holds reliably. 

Rule of thumb: prompt engineering solves something like 70% of LLM behavior problems outright. Do not skip it. But know it has a ceiling. 

P.S: To learn more about Context Engineering, read the blog here: 

Context Engineering for LLM Apps: Prompts, System Messages, Tools, and Memory 

Aishwarya Srinivasan 
· 
Jan 26 

When ChatGPT launched in late 2022, a new discipline emerged: prompt engineering. The ability to craft the perfect input to coax the right output from an AI became one of tech’s most sought-after skills, with some roles commanding salaries over $300,000. 

Read full story 
3. Fine-Tuning: Baking Behavior Directly Into the Model Weights 

Fine-tuning means actually updating the model’s weights by training it on your examples. You show it hundreds or thousands of (input, desired-output) pairs, and gradient descent nudges the parameters until your desired outputs become high-probability. 

The behavior gets baked in . A fine-tuned model doesn’t need a 4,000-token prompt to know your tone, because the tone is now part of who it is. Prompts get shorter, outputs get more consistent, and you can often run a much smaller (cheaper, faster) model at quality that rivals a frontier model on your narrow task. 

Full fine-tuning updates all the parameters. In 2026, this is almost never the right call for a product team. It’s expensive (think clusters of high-end GPUs for days), and it risks catastrophic forgetting , where the model gets better at your task and worse at everything else. It also chains you to one base-model checkpoint. When a better base model ships next quarter, you start over. 

That’s the gap adapters were invented to close. 

I am hosting a 6-week Mastering Agentic AI Certification with my co-founder Arvind Narayan , to help you build the skills and system-level understanding needed to become the top 0.1% of AI experts. 

This is not just for builders or engineers. In today’s AI landscape, being “technical” is no longer optional, even if you are in product, product marketing, GTM, sales, or partnerships. You don’t need to write code every day, but you do need to understand how these systems work. 

The idea of being a builder has also become far more accessible. With the range of no-code and low-code tools available today, you can build real agentic workflows and automations without being an engineer. 

In 6 weeks- we will be covering GenAI foundational concepts, RAG systems, Agentic AI Design patterns, Fine-tuning, AI evaluations, and AI security/ safety. 

There are no pre-req for the course, in our current cohort- we have >35% people from non-coding background! We will be teaching you deep-technical concepts and help you become a “builder”. Every week you will be building a project. There are 2 tracks for the project- low code/no-code for non-developers, and code-heavy for developers. 

Special 5% discount for my Substack family: https://maven.com/aishwarya-srinivasan/mastering-ai-agents?promoCode=AISH-SUBSTACK 

4. Adapters and LoRA: The Parameter-Efficient Middle Path 

Here’s the key insight behind LoRA (Low-Rank Adaptation) : you don’t need to rewrite all seven billion parameters to specialize a model. The change you want is low-rank, which means it can be expressed by two small matrices. 

So instead of editing a giant weight matrix W directly, you freeze W entirely and learn two tiny matrices, A and B , whose product gets added alongside it. You end up training roughly 0.1 to 1% of the parameter count . The base model never moves. 

The practical consequences are enormous: 

The trained artifact is a small adapter file , tens to low-hundreds of megabytes, not a multi-gigabyte model. 

Training fits on modest hardware. QLoRA goes further, quantizing the frozen base to 4-bit so you can fine-tune large models on a single workstation GPU. 

You get 90 to 95% of full fine-tuning quality for a fraction of the cost, and the toolchain is now mature enough that a YAML config is often all you write. (DoRA, a weight-decomposed variant, is a common default upgrade.) 

And the part that matters most architecturally: adapters are swappable. One base model stays loaded in memory, and you hot-swap a support adapter, a code adapter, or a legal-review adapter per request. You get specialization without maintaining a zoo of separate full models. Build an adapter library now and you’re set up far better than teams treating every use case as its own training project. 

For nearly every team that has genuinely decided to fine-tune in 2026, the answer is LoRA or QLoRA. Full fine-tuning is the rare exception, not the default. 

5. The Adaptation Spectrum: From Reversible Prompts to Sticky Weights 

It helps to stop thinking of these as three rival camps and see them as one spectrum: cheap, fast, and reversible on one end; powerful, slow, and “sticky” on the other 

The healthy way to move along it is left to right, only as far as you need. The canonical 2026 sequence is: Prompt, then RAG, then Fine-tune, then Distill. You don’t jump to the right end because it sounds serious. You earn your way there when the cheaper option provably hits a wall. 

Continue reading this post for free, courtesy of Aishwarya Srinivasan. 

Claim my free post 
Or purchase a paid subscription. 

© 2026 Aishwarya Srinivasan · Privacy ∙ Terms ∙ Collection notice 
Start your Substack Get the app 
Substack is the home for great culture
