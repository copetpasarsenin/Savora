/** @type {import('next').NextConfig} */
const nextConfig = {
  images: {
    remotePatterns: [
      {
        protocol: "https",
        hostname: "dbbjtxjfytgfqkwqwokm.supabase.co",
        pathname: "/storage/v1/object/public/**",
      },
      { protocol: "https", hostname: "images.unsplash.com" },
      { protocol: "https", hostname: "via.placeholder.com" },
    ],
  },
  // Halaman Admin lama yang sudah diganti dan tidak ada lagi di menu.
  async redirects() {
    return [
      { source: "/admin/verifikasi-umkm", destination: "/admin/verifikasi", permanent: false },
      { source: "/admin/listings", destination: "/admin/moderasi-listing", permanent: false },
      { source: "/admin/moderasi", destination: "/admin/customers", permanent: false },
    ];
  },
};

export default nextConfig;

