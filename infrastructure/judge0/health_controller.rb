class HealthController < ApplicationController
  def workers
    # The API and workers run in separate containers. Calling the instance
    # prune_dead_workers method here compares a remote worker's PID with the
    # API container process table and unregisters a healthy worker. Keep the
    # health endpoint read-only and exclude only registrations whose Resque
    # heartbeat has actually expired.
    expired_worker_ids = Resque::Worker.all_workers_with_expired_heartbeats.map(&:id).to_set
    live_workers = Resque.workers.reject { |worker| expired_worker_ids.include?(worker.id) }

    queues = Hash.new { |hash, queue| hash[queue] = [] }
    live_workers.each do |worker|
      worker.queues.each do |queue|
        queues[queue] << worker
      end
    end

    queue_names = (Resque.queues + queues.keys).uniq.sort
    json = queue_names.map do |queue|
      workers = queues[queue]
      {
        queue: queue,
        size: Resque.size(queue),
        available: workers.count,
        idle: workers.count { |worker| worker.idle? },
        working: workers.count { |worker| worker.working? },
        paused: workers.count { |worker| worker.paused? },
        failed: workers.sum { |worker| worker.failed }
      }
    end

    render json: json
  end
end
