export default {
  devIndicators: false,
  async rewrites() {
    return [
      { source: "/api/spans", destination: "http://127.0.0.1:8090/spans" },
    ];
  },
};
