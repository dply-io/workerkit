// Shows vars, a secret from .dev.vars (its length only, never the value) and version metadata.
export default {
  async fetch(req, env) {
    return Response.json({
      greeting: env.GREETING,
      features: env.FEATURES.split(","),
      apiKeyLength: env.API_KEY?.length ?? null,
      version: env.VERSION,
    });
  },
};
