# PEFT and Federated Fine-Tuning

PEFT and federated fine-tuning do not change the basic argument. They change the cost, privacy, and deployment shape of fine-tuning.

## PEFT

[[sources/2504.14117]] surveys parameter efficient fine-tuning methods. PEFT trains a small number of parameters, often adapters or low-rank updates, while most base model weights stay frozen.

That matters because full fine-tuning carries optimizer, gradient, activation, storage, and deployment costs. PEFT can make tuning practical for smaller teams, narrower tasks, and multi-adapter deployments.

## PEFT Strengths

- Lower training cost.
- Smaller artifacts.
- Easier task-specific adapters.
- Faster experimentation.
- Reduced storage compared with full model copies.
- Lower communication when updates move between clients or a server.

## PEFT Caveats

- Adapters still need representative data and held-out evals.
- Adapter routing can add operational complexity.
- Base model updates may require retesting adapters.
- Some tasks need deeper model changes than PEFT can provide.

## Federated Fine-Tuning

[[sources/2503.12016]] surveys federated fine-tuning. Federated setups train across distributed clients or organizations without centralizing raw data. It groups methods by general, personalized, and multi-domain adaptation.

This fits regulated domains, multi-tenant products, edge devices, and cross-organization learning.

## Federated Caveats

- Client data can be non-identical and unbalanced.
- Communication cost can dominate.
- Privacy attacks still matter, including attacks on updates and reconstructed information.
- Secure aggregation and governance add system burden.
- Evaluation becomes harder because data is scattered and client distributions differ.

## Practical Read

Use PEFT when fine-tuning is directionally right but full training is too heavy. Use federated fine-tuning when centralizing data is impossible or unacceptable. Add secure aggregation, privacy controls, and client-level evaluation explicitly. Both are engineering choices after the product need is clear.
